package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/model"
)

type FieldDefinition struct {
	Name    string            `json:"name"`
	Label   string            `json:"label"`
	Type    string            `json:"type"` // text | email | textarea | checkbox | secret | select2_from_array
	Options map[string]string `json:"options,omitempty"`
}

type Setting struct {
	model.Model

	ID          int64     `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Value       *string   `json:"value"`
	Field       string    `json:"field"`
	IsActive    bool      `json:"is_active" db:",default"`
	IsOpen      bool      `json:"is_open" db:",default"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	FieldDefinition FieldDefinition `json:"field_definition" db:"-"`
	HasSecret       bool            `json:"has_secret" db:"-"`
}

func (Setting) TableName() string { return "settings" }

func (s *Setting) ParseField() FieldDefinition {
	var def FieldDefinition
	_ = json.Unmarshal([]byte(s.Field), &def)
	if def.Name == "" {
		def.Name = "value"
	}
	if def.Label == "" {
		def.Label = s.Name
	}
	if def.Type == "" {
		def.Type = "text"
	}
	s.FieldDefinition = def
	return def
}

func (s Setting) IsSecret() bool {
	var def FieldDefinition
	_ = json.Unmarshal([]byte(s.Field), &def)
	return def.Type == "secret"
}
