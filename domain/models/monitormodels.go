package models

import "time"

type (
	AlertRules struct {
		IntervalSeconds   int             `json:"interval_seconds"`
		WindowMinutes     int             `json:"window_minutes"`
		ChecksBeforeAlert int             `json:"checks_before_alert"`
		JudgedPerCheck    int             `json:"judged_per_check"`
		Rules             map[string]Rule `json:"rules"`
	}

	Rule struct {
		Target
		Samples int    `json:"samples"`
		Help    string `json:"help"`
	}

	Measure struct {
		Value   float64 `json:"value"`
		Samples int     `json:"samples"`
	}

	Check struct {
		Name    string     `json:"name"`
		Status  string     `json:"status"`
		Value   float64    `json:"value"`
		Samples int        `json:"samples"`
		Limit   string     `json:"limit"`
		Help    string     `json:"help"`
		Since   *time.Time `json:"since,omitempty"`
	}

	Alert struct {
		Name    string     `json:"name"`
		Detail  string     `json:"detail"`
		Started time.Time  `json:"started"`
		Ended   *time.Time `json:"ended"`
	}

	MonitorStatus struct {
		Checked       time.Time `json:"checked"`
		WindowMinutes int       `json:"window_minutes"`
		Requests      int       `json:"requests"`
		Tokens        int       `json:"tokens"`
		Checks        []Check   `json:"checks"`
		Alerts        []Alert   `json:"alerts"`
		Problem       string    `json:"problem,omitempty"`
	}
)
