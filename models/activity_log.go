package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type BrowserDetail struct {
	IsMobile       bool   `json:"isMobile"`
	IsTablet       bool   `json:"isTablet"`
	IsDesktop      bool   `json:"isDesktop"`
	IsBot          bool   `json:"isBot"`
	UserAgent      string `json:"userAgent"`
	BrowserFamily  string `json:"browserFamily"`
	BrowserVersion string `json:"browserVersion"`
	OSFamily       string `json:"osFamily"`
	OSVersion      string `json:"osVersion"`
	DeviceFamily   string `json:"deviceFamily"`
}

type ActivityLog struct {
	model.Model

	ID            int64                    `json:"id"`
	LogName       *string                  `json:"log_name"`
	Description   string                   `json:"description"`
	Event         *string                  `json:"event"`
	SubjectType   *string                  `json:"subject_type"`
	SubjectID     *string                  `json:"subject_id"`
	CauserType    *string                  `json:"causer_type"`
	CauserID      *string                  `json:"causer_id"`
	IP            *string                  `json:"ip"`
	BrowserDetail *db.JSON[BrowserDetail]  `json:"browser_detail"`
	Properties    *db.JSON[map[string]any] `json:"properties"`
	BatchUUID     *string                  `json:"batch_uuid"`
	CreatedAt     time.Time                `json:"created_at"`
	UpdatedAt     time.Time                `json:"updated_at"`

	CauserName  string `json:"causer_name,omitempty" db:"-"`
	CauserEmail string `json:"causer_email,omitempty" db:"-"`
}

func (ActivityLog) TableName() string { return "activity_log" }
