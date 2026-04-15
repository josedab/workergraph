package domain

type QueueFilters struct {
	Environment string      `json:"environment"`
	RiskLevel   RiskLevel   `json:"risk_level"`
	Status      QueueStatus `json:"status"`
	OwnerID     string      `json:"owner_id"`
	Technology  Technology  `json:"technology"`
	Limit       int         `json:"limit"`
	Offset      int         `json:"offset"`
}

type JobFilters struct {
	QueueID       string    `json:"queue_id"`
	JobID         string    `json:"job_id"`
	Status        JobStatus `json:"status"`
	JobType       string    `json:"job_type"`
	CorrelationID string    `json:"correlation_id"`
	Limit         int       `json:"limit"`
	Offset        int       `json:"offset"`
}

type WorkerFilters struct {
	PoolID     string       `json:"pool_id"`
	Status     WorkerStatus `json:"status"`
	Region     string       `json:"region"`
	Technology Technology   `json:"technology"`
	Limit      int          `json:"limit"`
	Offset     int          `json:"offset"`
}

type IncidentFilters struct {
	Status   IncidentStatus   `json:"status"`
	Severity IncidentSeverity `json:"severity"`
	QueueID  string           `json:"queue_id"`
	Limit    int              `json:"limit"`
	Offset   int              `json:"offset"`
}

type SortField struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

type GraphQuery struct {
	Entity  string                 `json:"entity"`
	Filters map[string]interface{} `json:"filters"`
	Include []string               `json:"include"`
	Sort    []SortField            `json:"sort"`
	Limit   int                    `json:"limit"`
}
