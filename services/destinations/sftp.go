package destinations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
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

func (s *SftpDestination) StorageCapacity(_ context.Context) (*models.DestinationStorageCapacity, error) {
	sshClient, client, err := s.dial()
	if err != nil {
		return nil, err
	}
	defer sshClient.Close()
	defer client.Close()

	candidates := make([]string, 0, 3)
	seen := make(map[string]struct{}, 3)
	addCandidate := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
			candidates = append(candidates, p)
		}
	}
	if sub := strings.Trim(strings.TrimSpace(s.path), "/"); sub != "" {
		addCandidate(s.fullRemotePath(sub))
	}
	addCandidate(strings.TrimSpace(s.cfg.Root))
	addCandidate("/")

	var existingPath string
	for _, p := range candidates {
		if existingPath == "" {
			if _, statErr := client.Stat(p); statErr == nil {
				existingPath = p
			}
		}
		vfs, vfsErr := client.StatVFS(p)
		if vfsErr == nil && vfs != nil {
			unit := vfs.Frsize
			if unit == 0 {
				unit = vfs.Bsize
			}
			total := int64(unit * vfs.Blocks)
			avail := int64(unit * vfs.Bavail)
			if total > 0 {
				return models.NewDestinationStorageCapacity(total, avail), nil
			}
		}
	}

	if existingPath == "" {
		existingPath = "/"
	}
	if sess, sessErr := sshClient.NewSession(); sessErr == nil {
		defer sess.Close()
		quoted := "'" + strings.ReplaceAll(existingPath, "'", `'\''`) + "'"
		if out, dfErr := sess.CombinedOutput("df -Pk " + quoted); dfErr == nil {
			if total, avail, parseErr := ParseDFOutput(string(out)); parseErr == nil {
				return models.NewDestinationStorageCapacity(total, avail), nil
			}
		}
	}

	return nil, errors.New("remote SFTP server does not expose disk capacity (statvfs/df unavailable)")
}

// ParseDFOutput parses POSIX `df -Pk` output (including wrapped lines and
// mount points with spaces) and returns total and available bytes.
func ParseDFOutput(output string) (totalBytes, availableBytes int64, err error) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) < 2 {
		return 0, 0, errors.New("unexpected df output")
	}

	var dataFields []string
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		dataFields = append(dataFields, fields...)
	}

	for i, tok := range dataFields {
		if strings.HasSuffix(tok, "%") && i >= 3 {
			totalKiB, err1 := strconv.ParseInt(dataFields[i-3], 10, 64)
			availKiB, err2 := strconv.ParseInt(dataFields[i-1], 10, 64)
			if err1 == nil && err2 == nil && totalKiB >= 0 && availKiB >= 0 {
				return totalKiB * 1024, availKiB * 1024, nil
			}
		}
	}
	return 0, 0, errors.New("could not parse disk capacity from df output")
}

func (s *SftpDestination) Download(_ context.Context, _ *models.File) *web.Response {
	return web.Abort(http.StatusForbidden)
}
