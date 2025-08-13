package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"slices"
	"strings"
	"time"
	"woflo/utils"
)

// NodeData represents the interface that all node data types must implement
type NodeData interface {
	Validate() error
}

// BaseNodeData contains common fields for all node types
type BaseNodeData struct {
	Type string `json:"-"` // This will be set based on the node type
}

// DatabaseNodeData represents data for a database node
type DatabaseNodeData struct {
	BaseNodeData
	Query        string `json:"query" validate:"required"`
	CredentialID string `json:"credential_id" validate:"required"`
}

// Validate implements the NodeData interface for DatabaseNodeData
func (d DatabaseNodeData) Validate() error {
	if d.Query == "" {
		return fmt.Errorf("query is required for database node")

	}
	if d.CredentialID == "" {
		return fmt.Errorf("credential ID is required for database node")
	}
	return nil
}

// EmailAttachment represents an email attachment
type EmailAttachment struct {
	Filename string `json:"filename"`
	Content  []byte `json:"content"`
}

// EmailNodeData represents data for an email node
type EmailNodeData struct {
	BaseNodeData
	To              string            `json:"to" validate:"required,email"`
	Subject         string            `json:"subject" validate:"required"`
	UseTemplate     bool              `json:"use_template,omitempty"`
	TemplateID      string            `json:"template_id,omitempty"`
	Body            string            `json:"body,omitempty"`
	CredentialID    string            `json:"credential_id"`
	Attachments     []EmailAttachment `json:"attachments,omitempty"`
	AttachmentField string            `json:"attachment_field,omitempty"`
}

// Validate implements the NodeData interface for EmailNodeData
func (e EmailNodeData) Validate() error {
	if e.To == "" {
		return fmt.Errorf("to address is required for email node")
	}
	if e.Subject == "" {
		return fmt.Errorf("subject is required for email node")
	}
	return nil
}

// FileConverterNodeData represents data for a file converter node
type FileConverterNodeData struct {
	BaseNodeData
	SourceFormat string `json:"source_format" validate:"required,oneof=json csv xml yaml"`
	TargetFormat string `json:"target_format" validate:"required,oneof=json csv xml yaml"`
}

// Validate implements the NodeData interface for FileConverterNodeData
func (f FileConverterNodeData) Validate() error {
	if f.SourceFormat == "" {
		return fmt.Errorf("source_format is required for file-converter node")
	}
	if f.TargetFormat == "" {
		return fmt.Errorf("target_format is required for file-converter node")
	}
	validFormats := map[string]bool{"json": true, "csv": true, "xml": true, "yaml": true}
	if !validFormats[f.SourceFormat] || !validFormats[f.TargetFormat] {
		return fmt.Errorf("invalid format. supported formats: json, csv, xml, yaml")
	}
	return nil
}

// HTTPNodeData represents data for an HTTP request node
type HTTPNodeData struct {
	BaseNodeData
	Method       string          `json:"method" validate:"required,oneof=GET POST PUT PATCH DELETE HEAD OPTIONS"`
	URL          string          `json:"url" validate:"required,url"`
	CredentialID string          `json:"credential_id,omitempty"`
	SendHeaders  bool            `json:"send_headers,omitempty"`
	Headers      json.RawMessage `json:"headers,omitempty"` // Raw JSON object
	SendQuery    bool            `json:"send_query,omitempty"`
	QueryParams  json.RawMessage `json:"query_params,omitempty"` // Raw JSON object
	SendBody     bool            `json:"send_body,omitempty"`    // Raw JSON object
	Body         json.RawMessage `json:"body,omitempty"`         // Raw JSON (map, array, or string)

	// Content type for the request
	ContentType string `json:"content_type,omitempty"`

	// Authentication configuration
	AuthType string `json:"auth_type,omitempty"`
}

// Validate implements the NodeData interface for HTTPNodeData
func (h HTTPNodeData) Validate() error {
	if h.Method == "" {
		return fmt.Errorf("method is required for HTTP node")
	}
	if h.URL == "" {
		return fmt.Errorf("URL is required for HTTP node")
	}

	// Validate content type if body is provided
	if h.Body != nil && h.ContentType == "" {
		return fmt.Errorf("content_type is required when body is provided")
	}

	return nil
}

// WebhookNodeData represents data for a webhook node
type WebhookNodeData struct {
	BaseNodeData
	URL          string `json:"url" validate:"required,url"`
	Path         string `json:"path" validate:"required,url"`
	Method       string `json:"method" validate:"required,oneof=GET POST PUT PATCH DELETE"`
	AuthType     string `json:"auth_type" validate:"required,oneof=none api_key basic jwt`
	CredentialID string `json:"credential_id,omitempty"`
	//Headers     map[string]string `json:"headers,omitempty"`
	//Body        json.RawMessage   `json:"body,omitempty"`
	//ContentType string            `json:"content_type,omitempty"`
}

// Validate implements the NodeData interface for WebhookNodeData
func (w WebhookNodeData) Validate() error {
	if w.Path == "" {
		return fmt.Errorf("path is required for webhook node")
	}
	if w.Method == "" {
		return fmt.Errorf("method is required for webhook node")
	}

	// Validate auth type
	switch w.AuthType {
	case "api_key", "basic", "basic_auth", "jwt", "jwt_auth":
		if w.CredentialID == "" {
			return fmt.Errorf("credential_id is required for auth type: %s", w.AuthType)
		}
	case "none":
		// No additional validation needed
	default:
		return fmt.Errorf("invalid auth_type: %s", w.AuthType)
	}

	// Validate URL format
	//if !strings.HasPrefix(w.URL, "http://") && !strings.HasPrefix(w.URL, "https://") {
	//	return fmt.Errorf("webhook url must start with http:// or https://")
	//}

	return nil
}

// StringSlice is a []string that can also be unmarshaled from a single string
type StringSlice []string

// Accepts: ["mon","tue"]    → []string{"mon","tue"}
//
//	"mon"            → []string{"mon"}
//	"{{$input....}}" → []string{"{{$input....}}"}
func (ss *StringSlice) UnmarshalJSON(b []byte) error {
	// Array case
	if len(b) > 0 && b[0] == '[' {
		var tmp []string
		if err := json.Unmarshal(b, &tmp); err != nil {
			return err
		}
		*ss = tmp
		return nil
	}

	// String case
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	*ss = []string{s}
	return nil
}

type SchedulerNodeData struct {
	BaseNodeData
	Name string `json:"name"`
	//StartTime              time.Time `json:"start_time"`
	SchedulerType          string      `json:"scheduler_type" validate:"required,oneof=day seconds minutes hours weeks month cron"`
	DaysBetweenTriggers    string      `json:"days_between_triggers,omitempty"`
	SecondsBetweenTriggers string      `json:"seconds_between_triggers,omitempty"`
	MinutesBetweenTriggers string      `json:"minutes_between_triggers,omitempty"`
	HoursBetweenTriggers   string      `json:"hours_between_triggers,omitempty"`
	WeeksBetweenTriggers   string      `json:"weeks_between_triggers,omitempty"`
	MonthsBetweenTriggers  string      `json:"months_between_triggers,omitempty"`
	TriggerAtHour          string      `json:"trigger_at_hour,omitempty"`
	TriggerAtMinute        string      `json:"trigger_at_minute,omitempty"`
	TriggerOnWeekdays      StringSlice `json:"trigger_on_weekdays,omitempty"`
	TriggerOnDayOfMonth    string      `json:"trigger_on_day_of_month,omitempty"`
	CronExpression         string      `json:"cron_expression,omitempty"`
	CreatedAt              time.Time   `json:"created_at"`
	UpdatedAt              time.Time   `json:"updated_at"`
}

func (s SchedulerNodeData) Validate() error {
	//if s.StartTime.IsZero() {
	//	return errors.New("StartTime is required")
	//}

	switch strings.ToLower(s.SchedulerType) {
	case "day":
		if utils.StrtoInt(s.DaysBetweenTriggers) <= 0 {
			return errors.New("Days between triggers must be greater than 0")
		}
		if utils.StrtoInt(s.TriggerAtHour) < 0 || utils.StrtoInt(s.TriggerAtHour) > 23 {
			return errors.New("Trigger hour must be between 0 and 23")
		}
		if utils.StrtoInt(s.TriggerAtMinute) < 0 || utils.StrtoInt(s.TriggerAtMinute) > 59 {
			return errors.New("Trigger minute must be between 0 and 59")
		}

	case "seconds":
		if utils.StrtoInt(s.SecondsBetweenTriggers) <= 0 {
			return errors.New("Seconds between triggers must be greater than 0")
		}

	case "minutes":
		if utils.StrtoInt(s.MinutesBetweenTriggers) <= 0 {
			return errors.New("Minutes between triggers must be greater than 0")
		}

	case "hours":
		if utils.StrtoInt(s.HoursBetweenTriggers) <= 0 {
			return errors.New("Hours between triggers must be greater than 0")
		}
		if utils.StrtoInt(s.TriggerAtMinute) < 0 || utils.StrtoInt(s.TriggerAtMinute) > 59 {
			return errors.New("Trigger minute must be between 0 and 59")
		}

	case "weeks":
		if utils.StrtoInt(s.WeeksBetweenTriggers) <= 0 {
			return errors.New("Weeks between triggers must be greater than 0")
		}
		if len(s.TriggerOnWeekdays) == 0 {
			return errors.New("At least one weekday must be selected")
		}
		if utils.StrtoInt(s.TriggerAtHour) < 0 || utils.StrtoInt(s.TriggerAtHour) > 23 {
			return errors.New("Trigger hour must be between 0 and 23")
		}
		if utils.StrtoInt(s.TriggerAtMinute) < 0 || utils.StrtoInt(s.TriggerAtMinute) > 59 {
			return errors.New("Trigger minute must be between 0 and 59")
		}
		validDays := map[string]bool{
			"sunday": true, "monday": true, "tuesday": true, "wednesday": true,
			"thursday": true, "friday": true, "saturday": true,
		}
		for _, day := range s.TriggerOnWeekdays {
			if !validDays[strings.ToLower(day)] {
				return fmt.Errorf("Invalid day of week: %s", day)
			}
		}

	case "month":
		if utils.StrtoInt(s.MonthsBetweenTriggers) <= 0 {
			return errors.New("Months between triggers must be greater than 0")
		}
		if utils.StrtoInt(s.TriggerOnDayOfMonth) < 1 || utils.StrtoInt(s.TriggerOnDayOfMonth) > 31 {
			return errors.New("Day of month must be between 1 and 31")
		}
		if utils.StrtoInt(s.TriggerAtHour) < 0 || utils.StrtoInt(s.TriggerAtHour) > 23 {
			return errors.New("Trigger hour must be between 0 and 23")
		}
		if utils.StrtoInt(s.TriggerAtMinute) < 0 || utils.StrtoInt(s.TriggerAtMinute) > 59 {
			return errors.New("Trigger minute must be between 0 and 59")
		}

	case "cron":
		if s.CronExpression == "" {
			return errors.New("Cron expression is required for cron type")
		}
		// Basic validation for cron expression (5 or 6 fields)
		fields := strings.Fields(s.CronExpression)
		if len(fields) != 5 && len(fields) != 6 {
			return errors.New("Cron expression must have 5 or 6 fields")
		}
	}
	return nil
}

// WaitNodeData represents data for a wait node
type WaitNodeData struct {
	BaseNodeData
	WaitType  string  `json:"wait_type" validate:"required,oneof=duration until condition"`
	Duration  float64 `json:"duration,omitempty"`
	Unit      string  `json:"unit,omitempty" validate:"omitempty,oneof=seconds minutes hours days weeks months years"`
	WaitUntil string  `json:"wait_until,omitempty"`
}

// parseTime attempts to parse the input time string using various common formats
func parseTime(timeStr string) (time.Time, error) {
	if timeStr == "" {
		return time.Time{}, fmt.Errorf("time string is empty")
	}

	// List of time formats to try
	formats := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		time.RFC822,
		time.RFC1123,
		"2006-01-02",
	}

	var parsedTime time.Time
	var err error

	// Try parsing with each format
	for _, format := range formats {
		parsedTime, err = time.ParseInLocation(format, timeStr, time.Local)
		if err == nil {
			// If the time doesn't have a timezone, assume it's in local timezone
			if parsedTime.Location() == time.UTC {
				parsedTime = time.Date(
					parsedTime.Year(),
					parsedTime.Month(),
					parsedTime.Day(),
					parsedTime.Hour(),
					parsedTime.Minute(),
					parsedTime.Second(),
					parsedTime.Nanosecond(),
					time.Local,
				)
			}
			return parsedTime, nil
		}
	}

	return time.Time{}, fmt.Errorf("could not parse time '%s' with any known format", timeStr)
}

// Validate implements the NodeData interface for WaitNodeData
func (w WaitNodeData) Validate() error {
	switch w.WaitType {
	case "duration":
		if w.Duration <= 0 {
			return fmt.Errorf("positive duration is required for duration wait type")
		}
		if w.Unit == "" {
			return fmt.Errorf("unit is required for duration wait type")
		}

		// Validate unit is one of the allowed values
		validUnits := map[string]bool{
			"seconds": true,
			"minutes": true,
			"hours":   true,
			"days":    true,
			"weeks":   true,
			"months":  true,
			"years":   true,
		}
		if !validUnits[w.Unit] {
			return fmt.Errorf("invalid unit: %s, must be one of: seconds, minutes, hours, days, weeks, months, years", w.Unit)
		}

	case "until":
		if w.WaitUntil == "" {
			return fmt.Errorf("wait until date/time is required for until wait type")
		}

		// Validate the date/time format using our custom parser
		parsedTime, err := parseTime(w.WaitUntil)
		if err != nil {
			return fmt.Errorf("invalid date/time format: %v. Supported formats: RFC3339, 2006-01-02T15:04:05, 2006-01-02 15:04:05, etc.", err)
		}

		// Check if the time is in the future
		if time.Now().After(parsedTime) {
			return fmt.Errorf("target time '%s' is in the past", parsedTime.Format(time.RFC3339))
		}

	case "condition":
		// For future implementation of condition-based waiting
		// if w.WaitFor == "" {
		// 	return fmt.Errorf("wait condition is required for condition wait type")
		// }
		return fmt.Errorf("condition wait type is not yet implemented")

	default:
		return fmt.Errorf("invalid wait type: %s, must be one of: duration, until, condition", w.WaitType)
	}

	return nil
}

type ConditionalNodeData struct {
	BaseNodeData
	Conditions   []Condition `json:"conditions" validate:"required,min=1,dive"`
	LogicOp      string      `json:"logic_op,omitempty" validate:"omitempty,oneof=AND OR"`
	IgnoreCase   bool        `json:"ignore_case,omitempty"`
	ConvertTypes bool        `json:"convert_types,omitempty"`
}
type Condition struct {
	ID         string      `json:"id"`
	LeftValue  interface{} `json:"left_value"`
	Operator   string      `json:"operator" validate:"required,oneof=exists does_not_exist is_empty is_not_empty is_equal_to is_not_equal_to contains does_not_contain starts_with does_not_start_with ends_with does_not_end_with matches_regex does_not_match_regex is_greater_than is_less_than is_greater_than_or_equal_to is_less_than_or_equal_to is_after is_before is_after_or_equal_to is_before_or_equal_to is_true is_false length_equal_to length_not_equal_to length_greater_than length_less_than length_greater_than_or_equal_to length_less_than_or_equal_to"`
	RightValue interface{} `json:"right_value,omitempty"`
}

func (c *Condition) Validate() error {
	// Common validation
	if c.Operator == "" {
		return fmt.Errorf("operator is required")
	}

	// Check if right value is required for the operator
	requiresRightValue := !slices.Contains([]string{
		"exists", "does_not_exist", "is_empty", "is_not_empty",
		"is_true", "is_false",
	}, c.Operator)

	if requiresRightValue && c.RightValue == nil {
		return fmt.Errorf("right_value is required for operator: %s", c.Operator)
	}

	return nil
}

// Validate validates the condition node data
func (c *ConditionalNodeData) Validate() error {
	if len(c.Conditions) == 0 {
		return fmt.Errorf("at least one condition is required")
	}
	return nil
}

type TransformNodeData struct {
	BaseNodeData
	Keys []Transform `json:"keys"`
}

type Transform struct {
	CurrentKey string `json:"current_key"`
	NewKey     string `json:"new_key"`
}

func (t *TransformNodeData) Validate() error {
	if len(t.Keys) == 0 {
		return fmt.Errorf("at least one key is required")
	}
	return nil
}

type ConvertToFileNodeData struct {
	BaseNodeData        // Node type identifier (e.g., "convert_to_file")
	Operation    string `json:"operation"` // "json" or "csv"
	OutputField  string `json:"output_field"` // Where to store the generated file data in result
	AddBOM       bool   `json:"add_bom,omitempty"` // Add UTF-8 BOM to JSON
	Pretty       bool   `json:"pretty,omitempty"` // Indent JSON output
	//Encoding     string `json:"encoding,omitempty"`  // Currently unused (optional future support)
	FileName string `json:"file_name,omitempty"` // Filename override
	//JSONName     string `json:"json_file_name,omitempty"` // Filename override for JSON
	Delimiter string `json:"delimiter,omitempty"` // Delimiter for CSV (default: comma)
	//CSVName      string `json:"csv_file_name,omitempty"`  // Filename override for CSV
	HeaderRow bool `json:"header_row,omitempty"` // Include headers in CSV
}

func (c *ConvertToFileNodeData) Validate() error {
	if c.Operation == "" {
		return fmt.Errorf("operation is required")
	}
	if strings.ToLower(c.Operation) != "json" && strings.ToLower(c.Operation) != "csv" {
		return fmt.Errorf("invalid operation. supported operations: json, csv")
	}
	if c.OutputField == "" {
		return fmt.Errorf("output_field is required")
	}
	return nil
}

// ParseNodeData parses the raw node data into the appropriate struct based on node type
func ParseNodeData(nodeType string, data map[string]interface{}) (NodeData, error) {
	if data == nil {
		return nil, fmt.Errorf("node data is required")
	}

	// Convert the map to JSON bytes for unmarshaling
	jsonData, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal node data: %w", err)
	}

	var nodeData NodeData

	switch nodeType {
	case "database", "db", "postgres", "mysql", "mssql":
		nodeData = &DatabaseNodeData{}
	case "conditional", "if":
		nodeData = &ConditionalNodeData{}
	case "email", "sendemail", "smtp", "sendmail":
		nodeData = &EmailNodeData{}
	case "file-converter", "fileconverter":
		nodeData = &FileConverterNodeData{}
	case "httprequest", "http":
		nodeData = &HTTPNodeData{}
	case "webhook":
		nodeData = &WebhookNodeData{}
	case "wait":
		nodeData = &WaitNodeData{}
	case "scheduler":
		nodeData = &SchedulerNodeData{}
	case "transform":
		nodeData = &TransformNodeData{}
	case "convertfile":
		nodeData = &ConvertToFileNodeData{}
	case "approval":
		nodeData = &ApprovalNodeData{}
	case "approver":
		nodeData = &ApproverNodeData{}
	case "formsubmission":
		nodeData = &FormSubmissionNodeData{}
	default:
		return nil, fmt.Errorf("unsupported node type: %s", nodeType)
	}

	// Unmarshal the JSON data into the appropriate struct
	if err := json.Unmarshal(jsonData, nodeData); err != nil {
		return nil, fmt.Errorf("failed to unmarshal node data: %w", err)
	}

	// Set the node type
	switch v := nodeData.(type) {
	case *DatabaseNodeData:
		v.Type = "database"
	case *ConditionalNodeData:
		v.Type = "conditional"
	case *EmailNodeData:
		v.Type = "email"
	case *FileConverterNodeData:
		v.Type = "file-converter"
	case *HTTPNodeData:
		v.Type = "httprequest"
	case *WebhookNodeData:
		v.Type = "webhook"
	case *WaitNodeData:
		v.Type = "wait"
	case *SchedulerNodeData:
		v.Type = "scheduler"
	case *TransformNodeData:
		v.Type = "transform"
	case *ConvertToFileNodeData:
		v.Type = "convertfile"
	case *ApprovalNodeData:
		v.Type = "approval"
	case *ApproverNodeData:
		v.Type = "approver"
	case *FormSubmissionNodeData:
		v.Type = "formsubmission"
	}

	// Validate the node data
	if err := nodeData.Validate(); err != nil {
		return nil, err
	}
	return nodeData, nil
}

type ApprovalNodeData struct {
	BaseNodeData
	ApprovalTypeID string                 `json:"approval_type_id" validate:"required"`
	Data           map[string]interface{} `json:"data,omitempty" validate:"required"`
	AutoMap        bool                   `json:"auto_map,omitempty"`
}

func (a *ApprovalNodeData) Validate() error {
	if a.ApprovalTypeID == "" {
		return fmt.Errorf("approval_type_id is required")
	}
	//if a.Data == nil {
	//	return fmt.Errorf("data is required")
	//}
	return nil
}

type ApproverNodeData struct {
	BaseNodeData
	ApprovalTypeID    string         `json:"approval_type_id" validate:"required"`
	ApprovalRequestID string         `json:"approval_request_id" validate:"required"`
	ApprovalType      string         `json:"approval_type" validate:"required,oneof=parallel single"`
	ApprovalRule      string         `json:"approval_rule,omitempty" validate:"required,oneof=majority all any"`
	MinApprovalCount  int            `json:"min_approval_count,omitempty"`
	ApproversType     string         `json:"approvers_type" validate:"required,oneof=role department-manager user multi-user"`
	ApproversValues   pq.StringArray `json:"approvers_values" validate:"required"`
}

//type ApproverData struct {
//	ApproverID string `json:"approver_id" validate:"required"`
//	Name       string `json:"name,omitempty"`
//	Level      int    `json:"level,omitempty" gorm:"default:1"`
//}

func (a *ApproverNodeData) Validate() error {
	if a.ApprovalRequestID == "" {
		return fmt.Errorf("approval_request_id is required")
	}
	if a.ApprovalType == "" {
		return fmt.Errorf("approval_type is required")
	}
	if a.ApprovalType != "single" && a.ApprovalRule == "" {
		return fmt.Errorf("approval_rule is required")
	}
	//if a.ApprovalType == "single" && a.MinApprovalCount > 1 {
	//	return fmt.Errorf("min_approval_count must be 1 for single approval")
	//}
	if a.ApprovalRule != "majority" && a.ApprovalRule != "all" && a.ApprovalRule != "any" {
		return fmt.Errorf("approval_rule must be one of majority, all, any")
	}
	//if a.MinApprovalCount < 1 {
	//	return fmt.Errorf("min_approval_count must be greater than 0")
	//}
	if a.ApproversType == "" {
		return fmt.Errorf("approvers_type is required")
	}
	if a.ApproversValues == nil || len(a.ApproversValues) == 0 {
		return fmt.Errorf("approvers_values is required")
	}
	return nil
}

type FormSubmissionNodeData struct {
	BaseNodeData
	ApprovalTypeID string `json:"approval_type_id" validate:"required"`
	DueDays        int    `json:"due_days,omitempty"`
}

//Status         string                 `json:"status,omitempty" gorm:"not null;default:'pending'" validate:"oneof=pending approved rejected cancelled in_progress"`
//Priority       string                 `json:"priority,omitempty" gorm:"not null;default:'medium'" validate:"oneof=low medium high urgent"`
//CurrentLevel   int                    `json:"current_level,omitempty" gorm:"default:1"`
//FormData       map[string]interface{} `json:"form_data" validate:"required"`

func (f *FormSubmissionNodeData) Validate() error {
	if f.ApprovalTypeID == "" {
		return fmt.Errorf("approval_type_id is required")
	}
	return nil
}
