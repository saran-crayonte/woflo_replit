package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"woflo/models"
)

func TestBuildDatabaseQuery(t *testing.T) {
	tests := []struct {
		name     string
		nodeData models.JSONB
		want     string
		wantErr  bool
	}{
		{
			name: "Simple SELECT with WHERE",
			nodeData: models.JSONB{
				"operation": "select",
				"table":     "users",
				"columns":   []interface{}{"id", "name", "email"},
				"where": map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{
							"field":    "status",
							"operator": "=",
							"value":    "active",
						},
					},
				},
			},
			want:    "SELECT id, name, email FROM users WHERE status = 'active'",
			wantErr: false,
		},
		{
			name: "SELECT with multiple conditions and AND/OR",
			nodeData: models.JSONB{
				"operation": "select",
				"table":     "orders",
				"where": map[string]interface{}{
					"logicalOp": "AND",
					"conditions": []interface{}{
						map[string]interface{}{
							"field":    "status",
							"operator": "=",
							"value":    "completed",
						},
						map[string]interface{}{
							"logicalOp": "OR",
							"group": []interface{}{
								map[string]interface{}{
									"field":    "amount",
									"operator": ">",
									"value":    100,
								},
								map[string]interface{}{
									"field":    "is_vip",
									"operator": "=",
									"value":    true,
								},
							},
						},
					},
				},
			},
			want:    "SELECT * FROM orders WHERE status = 'completed' AND (amount > 100 OR is_vip = TRUE)",
			wantErr: false,
		},
		{
			name: "SELECT with IN operator",
			nodeData: models.JSONB{
				"operation": "select",
				"table":     "products",
				"where": map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{
							"field":    "category",
							"operator": "IN",
							"value":    []interface{}{"electronics", "gadgets"},
						},
					},
				},
			},
			want:    "SELECT * FROM products WHERE category IN ('electronics', 'gadgets')",
			wantErr: false,
		},
		{
			name: "SELECT with BETWEEN operator",
			nodeData: models.JSONB{
				"operation": "select",
				"table":     "orders",
				"where": map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{
							"field":    "order_date",
							"operator": "BETWEEN",
							"value":    []interface{}{"2023-01-01", "2023-12-31"},
						},
					},
				},
			},
			want:    "SELECT * FROM orders WHERE order_date BETWEEN '2023-01-01' AND '2023-12-31'",
			wantErr: false,
		},
		{
			name: "SELECT with string operations",
			nodeData: models.JSONB{
				"operation": "select",
				"table":     "users",
				"where": map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{
							"field":    "email",
							"operator": "ENDS WITH",
							"value":    "@example.com",
						},
					},
				},
			},
			want:    "SELECT * FROM users WHERE email LIKE '%@example.com' ESCAPE '\\'",
			wantErr: false,
		},
		{
			name: "SELECT with JSON operations",
			nodeData: models.JSONB{
				"operation": "select",
				"table":     "users",
				"where": map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{
							"field":    "preferences",
							"operator": "JSON CONTAINS",
							"value":    `{"notifications":true}`,
						},
					},
				},
			},
			want:    `SELECT * FROM users WHERE preferences::jsonb @> '{"notifications":true}'::jsonb`,
			wantErr: false,
		},
		{
			name: "Invalid operator",
			nodeData: models.JSONB{
				"operation": "select",
				"table":     "users",
				"where": map[string]interface{}{
					"conditions": []interface{}{
						map[string]interface{}{
							"field":    "status",
							"operator": "INVALID_OP",
							"value":    "active",
						},
					},
				},
			},
			want:    "",
			wantErr: true,
		},
		{
			name: "Missing required fields",
			nodeData: models.JSONB{
				"operation": "select",
				"table":     "",
			},
			want:    "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildDatabaseQuery(tt.nodeData)
			if (err != nil) != tt.wantErr {
				t.Errorf("buildDatabaseQuery() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestBuildCondition(t *testing.T) {
	tests := []struct {
		name     string
		field    string
		operator string
		value    interface{}
		want     string
		wantErr  bool
	}{
		{
			name:     "Equals operator",
			field:    "status",
			operator: "=",
			value:    "active",
			want:     "status = 'active'",
			wantErr:  false,
		},
		{
			name:     "Not equals operator",
			field:    "status",
			operator: "!=",
			value:    "inactive",
			want:     "status != 'inactive'",
			wantErr:  false,
		},
		{
			name:     "Greater than operator",
			field:    "age",
			operator: ">",
			value:    18,
			want:     "age > 18",
			wantErr:  false,
		},
		{
			name:     "IS NULL",
			field:    "deleted_at",
			operator: "IS NULL",
			value:    nil,
			want:     "deleted_at IS NULL",
			wantErr:  false,
		},
		{
			name:     "STARTS WITH",
			field:    "name",
			operator: "STARTS WITH",
			value:    "John",
			want:     "name LIKE 'John%' ESCAPE '\\'",
			wantErr:  false,
		},
		{
			name:     "ENDS WITH",
			field:    "email",
			operator: "ENDS WITH",
			value:    "@example.com",
			want:     "email LIKE '%@example.com' ESCAPE '\\'",
			wantErr:  false,
		},
		{
			name:     "CONTAINS",
			field:    "description",
			operator: "CONTAINS",
			value:    "urgent",
			want:     "description LIKE '%urgent%' ESCAPE '\\'",
			wantErr:  false,
		},
		{
			name:     "Invalid operator",
			field:    "status",
			operator: "INVALID_OP",
			value:    "active",
			want:     "",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildCondition(tt.field, tt.operator, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("buildCondition() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}
