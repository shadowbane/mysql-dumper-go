package destinations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"go.laravel.com/web"

	"app/models"
	"app/services/backupconfig"
)

type SftpDestination struct {
	disk string
	path string
	cfg  backupconfig.SFTPConfig
}

func NewSftp(disk, basePath string, cfg backupconfig.SFTPConfig) *SftpDestination {
	return &SftpDestination{disk: disk, path: basePath, cfg: cfg}
}

func (s *SftpDestination) ID() string   { return "sftp_" + s.disk }
func (s *SftpDestination) Disk() string { return s.disk }

func (s *SftpDestination) dial() (*ssh.Client, *sftp.Client, error) {
	if s.cfg.Host == "" || s.cfg.Username == "" {
		return nil, nil, fmt.Errorf("sftp destination %q is missing host or username configuration", s.disk)
	}

	var authMethods []ssh.AuthMethod
	var keyErr error

	parseKey := func(raw []byte, label string) {
		var signer ssh.Signer
		var err error
		if s.cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(raw, []byte(s.cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(raw)
		}
		if err != nil {
			keyErr = fmt.Errorf("parse private key (%s): %w", label, err)
			return
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	if strings.TrimSpace(s.cfg.PrivateKeyPEM) != "" {
		parseKey([]byte(s.cfg.PrivateKeyPEM), "inline encrypted key")
	} else if s.cfg.PrivateKey != "" {
		keyBytes, err := os.ReadFile(s.cfg.PrivateKey)
		if err != nil {
			keyErr = fmt.Errorf("read private key %q: %w", s.cfg.PrivateKey, err)
		} else {
			parseKey(keyBytes, s.cfg.PrivateKey)
		}
	}
	if !s.cfg.KeyOnly && s.cfg.Password != "" {
		authMethods = append(authMethods, ssh.Password(s.cfg.Password))
	}
	if len(authMethods) == 0 {
		if keyErr != nil {
			return nil, nil, fmt.Errorf("sftp destination %q private key error: %w", s.disk, keyErr)
		}
		if s.cfg.KeyOnly {
			return nil, nil, fmt.Errorf("sftp destination %q requires an SSH private key", s.disk)
		}
		return nil, nil, fmt.Errorf("sftp destination %q has no password or readable private key configured", s.disk)
	}

	sshCfg := &ssh.ClientConfig{
		User:            s.cfg.Username,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         s.cfg.Timeout,
	}

	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	sshClient, err := ssh.Dial("tcp", addr, sshCfg)
	if err != nil {
		return nil, nil, fmt.Errorf("sftp dial %s: %w", addr, err)
	}
	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		_ = sshClient.Close()
		return nil, nil, fmt.Errorf("sftp client init: %w", err)
	}
	return sshClient, sftpClient, nil
}

func (s *SftpDestination) TestConnection(_ context.Context) error {
	sshClient, client, err := s.dial()
	if err != nil {
		return err
	}
	defer sshClient.Close()
	defer client.Close()

	root := strings.TrimSpace(s.cfg.Root)
	if root != "" {
		if _, err := client.Stat(root); err != nil {
			return fmt.Errorf("sftp root %q not accessible: %w", root, err)
		}
	}
	return nil
}

func (s *SftpDestination) fullRemotePath(rel string) string {
	root := strings.TrimRight(strings.TrimSpace(s.cfg.Root), "/")
	if root == "" {
		return "/" + strings.TrimLeft(rel, "/")
	}
	return root + "/" + strings.TrimLeft(rel, "/")
}

func (s *SftpDestination) Store(ctx context.Context, backupLogID, tempFilePath, filename string) (string, error) {
	finalRelPath := joinRemotePath(s.path, filename)
	remotePath := s.fullRemotePath(finalRelPath)

	hash, expectedSize, err := computeFileMD5(tempFilePath)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: %w", s.disk, err)
	}

	sshClient, client, err := s.dial()
	if err != nil {
		return "", fmt.Errorf("%s destination failed: %w", s.disk, err)
	}
	defer sshClient.Close()
	defer client.Close()

	if err := client.MkdirAll(path.Dir(remotePath)); err != nil {
		return "", fmt.Errorf("%s destination failed: mkdir %s: %w", s.disk, path.Dir(remotePath), err)
	}

	src, err := os.Open(tempFilePath)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: open temp file: %w", s.disk, err)
	}
	defer src.Close()

	dst, err := client.Create(remotePath)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: create remote file: %w", s.disk, err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = client.Remove(remotePath)
		return "", fmt.Errorf("%s destination failed: upload stream: %w", s.disk, err)
	}
	if err := dst.Close(); err != nil {
		_ = client.Remove(remotePath)
		return "", fmt.Errorf("%s destination failed: close remote file: %w", s.disk, err)
	}

	info, err := client.Stat(remotePath)
	if err != nil {
		_ = client.Remove(remotePath)
		return "", fmt.Errorf("%s destination failed: stat remote file: %w", s.disk, err)
	}
	if info.Size() != expectedSize {
		_ = client.Remove(remotePath)
		return "", fmt.Errorf("%s destination failed: stored file size mismatch (expected %d bytes, got %d)", s.disk, expectedSize, info.Size())
	}

	if _, err := createFileRecord(ctx, backupLogID, s.ID(), s.disk, filename, finalRelPath, expectedSize, hash); err != nil {
		_ = client.Remove(remotePath)
		return "", fmt.Errorf("%s destination failed: %w", s.disk, err)
	}
	return finalRelPath, nil
}

func (s *SftpDestination) DeleteFile(ctx context.Context, file *models.File) error {
	sshClient, client, err := s.dial()
	if err != nil {
		return err
	}
	defer sshClient.Close()
	defer client.Close()

	remotePath := s.fullRemotePath(file.Path)
	_, statErr := client.Stat(remotePath)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if statErr == nil {
		if err := client.Remove(remotePath); err != nil {
			return err
		}
	}
	return softDeleteFileRecord(ctx, file)
}

func (s *SftpDestination) Download(_ context.Context, file *models.File) *web.Response {
	sshClient, client, err := s.dial()
	if err != nil {
		return web.Fail(err)
	}
	remotePath := s.fullRemotePath(file.Path)
	if _, err := client.Stat(remotePath); err != nil {
		_ = client.Close()
		_ = sshClient.Close()
		return web.Abort(404)
	}

	return web.StreamDownload(file.Filename, func(w io.Writer) error {
		defer sshClient.Close()
		defer client.Close()
		rf, err := client.Open(remotePath)
		if err != nil {
			return err
		}
		defer rf.Close()
		_, err = io.Copy(w, rf)
		return err
	})
}
