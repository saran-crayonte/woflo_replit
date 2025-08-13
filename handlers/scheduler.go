package handlers

import (
	"encoding/json"
	"fmt"
	"github.com/robfig/cron/v3"
	"log"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"woflo/database"
	"woflo/models"
	"woflo/utils"
)

var (
	CronScheduler *cron.Cron
	JobEntries    sync.Map
)

func InitializeScheduler() error {
	CronScheduler = cron.New(cron.WithSeconds())
	CronScheduler.Start()

	err := loadExistingJobs()
	return err
}

func loadExistingJobs() error {
	// Clear existing entries
	JobEntries.Range(func(key, value interface{}) bool {
		CronScheduler.Remove(value.(cron.EntryID))
		JobEntries.Delete(key)
		return true
	})

	// Fetch active workflows that contain at least one scheduler-type node
	var workflows []models.Workflow

	subQuery := database.GetDB().
		Model(&models.WorkflowNode{}).
		Select("workflow_id").
		Where("type = ?", "scheduler")

	err := database.GetDB().
		Where("status = ?", models.WorkflowStatusActive).
		Where("id IN (?)", subQuery).
		Preload("Nodes", "type = ?", "scheduler").
		Find(&workflows).Error
	if err != nil {
		log.Printf("Failed to fetch active workflows: %v", err)
		return fmt.Errorf("Failed to fetch active workflows: %v", err)
	}

	type schedulerWithNode struct {
		scheduler *models.SchedulerNodeData
		nodeID    string
	}

	var schedulers []schedulerWithNode

	for i := range workflows {
		for _, node := range workflows[i].Nodes {
			var schedulerData models.SchedulerNodeData
			dataBytes, err := json.Marshal(node.Data)
			if err != nil {
				log.Printf("Failed to marshal node data for node %s: %v", node.ID, err)
				continue
			}
			if err := json.Unmarshal(dataBytes, &schedulerData); err != nil {
				log.Printf("Failed to parse scheduler data for node %s: %v", node.ID, err)
				continue
			}

			// Include all nodes regardless of start time
			schedulers = append(schedulers, schedulerWithNode{
				scheduler: &schedulerData,
				nodeID:    node.ID.String(),
			})
		}
	}

	// Schedule each loaded scheduler definition
	for _, item := range schedulers {
		if err := ScheduleJob(item.nodeID, item.scheduler); err != nil {
			return fmt.Errorf("Error scheduling job %s: %v", item.scheduler.Name, err)
		}
	}

	return nil
}

//func loadExistingJobs() error {
//	// Clear existing entries
//	JobEntries.Range(func(key, value interface{}) bool {
//		CronScheduler.Remove(value.(cron.EntryID))
//		JobEntries.Delete(key)
//		return true
//	})
//
//	// Fetch active workflows that contain at least one scheduler-type node
//	var workflows []models.Workflow
//
//	subQuery := database.GetDB().
//		Model(&models.WorkflowNode{}).
//		Select("workflow_id").
//		Where("type = ?", "schedule")
//
//	err := database.GetDB().
//		Where("status = ?", models.WorkflowStatusActive).
//		Where("id IN (?)", subQuery).
//		Preload("Nodes", "type = ?", "scheduler").
//		Find(&workflows).Error
//	if err != nil {
//		log.Printf("Failed to fetch active workflows: %v", err)
//		return fmt.Errorf("Failed to fetch active workflows: %v", err)
//	}
//
//	var schedulers []*models.SchedulerNodeData
//
//	for _, wf := range workflows {
//		for _, n := range wf.Nodes {
//
//			// Marshal map[string]interface{} into JSON bytes
//			dataBytes, err := json.Marshal(n.Data)
//			if err != nil {
//				log.Printf("Failed to marshal node data for workflow %s: %v", wf.ID, err)
//				continue
//			}
//
//			// Unmarshal into a single SchedulerNodeData struct
//			var scheduler models.SchedulerNodeData
//			if err := json.Unmarshal(dataBytes, &scheduler); err != nil {
//				log.Printf("Failed to unmarshal node data for workflow %s: %v", wf.ID, err)
//				return fmt.Errorf("Unknown scheduler node data format in workflow %s", wf.ID)
//			}
//
//			schedulers = append(schedulers, &scheduler)
//		}
//	}
//
//	// Schedule each loaded scheduler definition
//	for _, s := range schedulers {
//		if err := ScheduleJob(s); err != nil {
//			return fmt.Errorf("Error scheduling job %d: %v", s.ID, err)
//		}
//	}
//
//	return nil
//}

func ScheduleJob(nodeID string, s *models.SchedulerNodeData) error {
	if _, exists := JobEntries.Load(nodeID); exists {
		log.Printf("Scheduler: %s already exists, skipping", s.Name)
		return nil
		//return fmt.Errorf("Scheduler: %s already exists, skipping", s.Name)
	}

	scheduleStr, err := generateCronSchedule(s)
	if err != nil {
		log.Printf("Error generating schedule for %s: %v", s.Name, err)
		return nil
	}

	entryID, err := CronScheduler.AddFunc(scheduleStr, func() {
		exc := NewExecutionHandler(slog.Default())
		if err := exc.TriggerWorkflowFromScheduler(nodeID); err != nil {
			log.Printf("Failed to trigger workflow from scheduler: %v", err)
			return
		}
	})
	//entryID, err := CronScheduler.AddFunc(scheduleStr, func() {
	//	log.Printf("Scheduler %s triggered at %s", s.Name, time.Now().Format(time.RFC3339))
	//})

	if err != nil {
		log.Printf("Error scheduling %s: %v", s.Name, err)
		return nil
	}

	JobEntries.Store(nodeID, entryID)
	log.Printf("%s Scheduler %s scheduled for %s", s.SchedulerType, s.Name, scheduleStr)
	return nil
	//clogger.Info("Job " + strconv.Itoa(s.ID) + " scheduled for " + scheduleStr)
}

func generateCronSchedule(s *models.SchedulerNodeData) (string, error) {
	switch strings.ToLower(s.SchedulerType) {
	case "day":
		// Format: "Minute Hour */Days * *" (runs every N days at specified time)
		return fmt.Sprintf("0 %s %s */%s * * ",
			s.TriggerAtMinute,
			s.TriggerAtHour,
			s.DaysBetweenTriggers,
		), nil

	case "seconds":
		// For seconds, we need to use @every syntax
		return fmt.Sprintf("@every %ss", s.SecondsBetweenTriggers), nil

	case "minutes":
		// For minutes, we can use either @every or */N * * * *
		//if s.MinutesBetweenTriggers == 1 {
		//	return "* * * * *", nil // Every minute
		//}
		//return fmt.Sprintf("*/%d * * * *", s.MinutesBetweenTriggers), nil
		if utils.StrtoInt(s.MinutesBetweenTriggers) <= 0 {
			return "", fmt.Errorf("minutes_between_triggers must be greater than 0")
		}
		// Add seconds field (0) at the beginning of the cron expression
		return fmt.Sprintf("0 */%s * * * *", s.MinutesBetweenTriggers), nil

	case "hours":
		// Format: "Minute */Hours * * *" (runs every N hours at specified minute)
		return fmt.Sprintf("0 %s */%s * * *",
			s.TriggerAtMinute,
			s.HoursBetweenTriggers,
		), nil

	case "weeks":
		// Convert weekdays to numbers (0-6, where 0 is Sunday)
		dayMap := map[string]int{
			"sunday": 0, "monday": 1, "tuesday": 2, "wednesday": 3,
			"thursday": 4, "friday": 5, "saturday": 6,
		}
		var days []string
		for _, day := range s.TriggerOnWeekdays {
			if d, ok := dayMap[strings.ToLower(day)]; ok {
				days = append(days, strconv.Itoa(d))
			}
		}
		if len(days) == 0 {
			return "", fmt.Errorf("no valid days specified")
		}

		// Format: "Minute Hour * * DayOfWeek" (runs on specific days at specified time)
		// For multiple days: "Minute Hour * * 1,3,5" (for Mon, Wed, Fri)
		// For every N weeks: "Minute Hour * * DayOfWeek#N"
		dayOfWeek := strings.Join(days, ",")
		if utils.StrtoInt(s.WeeksBetweenTriggers) > 1 {
			dayOfWeek = fmt.Sprintf("%s#%s", dayOfWeek, s.WeeksBetweenTriggers)
		}

		return fmt.Sprintf("0 %s %s * * %s",
			s.TriggerAtMinute,
			s.TriggerAtHour,
			dayOfWeek,
		), nil

	case "month":
		// Format: "Minute Hour DayOfMonth */Months *" (runs every N months on specified day at specified time)
		return fmt.Sprintf("0 %s %s %s */%s *",
			s.TriggerAtMinute,
			s.TriggerAtHour,
			s.TriggerOnDayOfMonth,
			s.MonthsBetweenTriggers,
		), nil

	case "cron":
		parts := strings.Fields(s.CronExpression)
		switch len(parts) {
		case 5:
			// Standard 5-field cron (minute hour day-of-month month day-of-week)
			// Add seconds field at the beginning
			return "0 " + s.CronExpression, nil
		case 6:
			// Already in 6-field format with seconds
			return s.CronExpression, nil
		default:
			return "", fmt.Errorf("cron expression must have 5 or 6 fields")
		}

	default:
		return "", fmt.Errorf("unknown scheduler type: %s", s.SchedulerType)
	}
}

// Time Expression Parser

const (
	timeFormat = "02-01-2006 15:04:05" // New timestamp format
)

var timeExprRegex = regexp.MustCompile(`([+-])\s*(\d+)\s*(years?|months?|weeks?|days?|hours?|minutes?|seconds?)`)

func parseCompoundDuration(expr string, base time.Time) time.Time {
	currentTime := base
	matches := timeExprRegex.FindAllStringSubmatch(expr, -1)

	for _, match := range matches {
		if len(match) != 4 {
			continue
		}

		operator := match[1]
		valueStr := match[2]
		unit := strings.TrimSuffix(strings.ToLower(match[3]), "s")

		value, err := strconv.Atoi(valueStr)
		if err != nil {
			continue
		}

		if operator == "-" {
			value = -value
		}

		switch unit {
		case "second":
			currentTime = currentTime.Add(time.Duration(value) * time.Second)
		case "minute":
			currentTime = currentTime.Add(time.Duration(value) * time.Minute)
		case "hour":
			currentTime = currentTime.Add(time.Duration(value) * time.Hour)
		case "day":
			currentTime = currentTime.AddDate(0, 0, value)
		case "week":
			currentTime = currentTime.AddDate(0, 0, value*7)
		case "month":
			currentTime = currentTime.AddDate(0, value, 0)
		case "year":
			currentTime = currentTime.AddDate(value, 0, 0)
		}
	}

	return currentTime
}

// RemoveScheduler removes a scheduler job by node ID
func RemoveScheduler(nodeID string) {
	if entryID, exists := JobEntries.LoadAndDelete(nodeID); exists {
		// Remove from cron scheduler
		CronScheduler.Remove(entryID.(cron.EntryID))
		// Remove from JobEntries map
		JobEntries.Delete(nodeID)
		log.Printf("Removed scheduler job for node ID: %s", nodeID)
	}
}
