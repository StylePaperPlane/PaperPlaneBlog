package contracts

type MusicPlayRequest struct {
	LeaseID string `json:"leaseId" format:"uuid"`
}

type AnalyticsCounts struct {
	Lifetime int64 `json:"lifetime"`
	Week     int64 `json:"week"`
	Today    int64 `json:"today"`
}

type AnalyticsDay struct {
	Date  string `json:"date" format:"date"`
	Count int64  `json:"count"`
}

type AnalyticsEntry struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	AnalyticsCounts
}

type AnalyticsReport struct {
	Timezone    string           `json:"timezone"`
	Site        AnalyticsCounts  `json:"site"`
	Days        []AnalyticsDay   `json:"days"`
	Articles    []AnalyticsEntry `json:"articles"`
	Music       []AnalyticsEntry `json:"music"`
	MusicActive bool             `json:"musicActive"`
}
