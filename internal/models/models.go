package models

type UserProfile struct {
	Name     string `json:"name"`
	Initials string `json:"initials"`
}

type Device struct {
	ID        string `json:"id"`
	RoomID    string `json:"roomId"`
	Nama      string `json:"nama"`
	Jumlah    string `json:"jumlah"`
	Type      string `json:"type"`
	IsOn      bool   `json:"isOn"`
	Favorit   bool   `json:"favorit"`
	Speed     int    `json:"speed"`
	Mode      string `json:"mode"`
	IsOnline  bool   `json:"isOnline"`
	MQTTTopic string `json:"mqttTopic"`
	UpdatedAt string `json:"updatedAt"`
}

type Room struct {
	ID      string   `json:"id"`
	Nama    string   `json:"nama"`
	Devices []Device `json:"devices"`
}

type EnergyUsage struct {
	Date           string  `json:"date"`
	Kwh            float64 `json:"kwh"`
	ComparisonText string  `json:"comparisonText"`
}

type EnergyBarPoint struct {
	Label  string  `json:"label"`
	Kwh    float64 `json:"kwh"`
	CostRp int     `json:"costRp"`
}

type RoomEnergyBreakdown struct {
	RoomName      string  `json:"roomName"`
	Kwh           float64 `json:"kwh"`
	Percentage    float64 `json:"percentage"`
	ActiveDevices int     `json:"activeDevices"`
}

type EnergyStats struct {
	Period          string                `json:"period"`
	TotalKwh        float64               `json:"totalKwh"`
	EstimatedCostRp int                   `json:"estimatedCostRp"`
	SavingPercent   int                   `json:"savingPercent"`
	Points          []EnergyBarPoint      `json:"points"`
	RoomBreakdowns  []RoomEnergyBreakdown `json:"roomBreakdowns"`
}

type NotificationItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	TimeAgo  string `json:"timeAgo"`
	Category string `json:"category"`
	IsRead   bool   `json:"isRead"`
}

type SmartSchedule struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	TimeLabel   string `json:"timeLabel"`
	Description string `json:"description"`
	IsActive    bool   `json:"isActive"`
}

type HomeMember struct {
	Name     string `json:"name"`
	Role     string `json:"role"`
	Initials string `json:"initials"`
}

type SmartSettings struct {
	ActiveScene        string          `json:"activeScene"`
	SmartNotifications bool            `json:"smartNotifications"`
	AutoEcoMode        bool            `json:"autoEcoMode"`
	FingerprintLock    bool            `json:"fingerprintLock"`
	AutoSync           bool            `json:"autoSync"`
	Schedules          []SmartSchedule `json:"schedules"`
	Members            []HomeMember    `json:"members"`
}

type RealtimeEvent struct {
	Type      string `json:"type"`
	Payload   any    `json:"payload"`
	Timestamp string `json:"timestamp"`
}
