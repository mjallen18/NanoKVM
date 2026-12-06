package proto

type GetNebulaStatusRsp struct {
	Installed           bool   `json:"installed"`
	Configured          bool   `json:"configured"`
	Running             bool   `json:"running"`
	Autostart           bool   `json:"autostart"`
	IP                  string `json:"ip"`
	LighthouseReachable bool   `json:"lighthouseReachable"`
	Version             string `json:"version"`
}

type SetNebulaConfigReq struct {
	Config string `json:"config" binding:"required"`
}

type SetNebulaAutostartReq struct {
	Enabled bool `json:"enabled"`
}

type GetNebulaConfigRsp struct {
	Exists      bool     `json:"exists"`
	Lighthouses []string `json:"lighthouses"`
}
