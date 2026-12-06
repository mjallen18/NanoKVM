package nebula

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type Service struct{}

func NewService() *Service {
	return &Service{}
}

func (s *Service) Install(c *gin.Context) {
	var rsp proto.Response

	if !isInstalled() {
		if err := install(); err != nil {
			rsp.ErrRsp(c, -1, "install failed")
			return
		}
	}

	rsp.OkRsp(c)
	log.Debugf("install nebula successfully")
}

func (s *Service) Uninstall(c *gin.Context) {
	var rsp proto.Response

	_ = stop()
	_ = disableAutostart()
	_ = os.Remove(NebulaPath)
	_ = os.RemoveAll(filepath.Dir(ConfigPath))

	rsp.OkRsp(c)
	log.Debugf("uninstall nebula successfully")
}

func (s *Service) GetStatus(c *gin.Context) {
	var rsp proto.Response

	status := proto.GetNebulaStatusRsp{
		Installed:  isInstalled(),
		Configured: isConfigured(),
		Autostart:  isAutostart(),
	}

	if status.Installed {
		status.Version = version()
	}

	if status.Installed && status.Configured {
		status.Running = isRunning()
	}

	if status.Running {
		if summary, err := readSummary(); err == nil {
			status.IP = interfaceIP(summary.TunDev)
			if len(summary.Lighthouses) > 0 {
				status.LighthouseReachable = pingCached(summary.Lighthouses[0])
			}
		}
	}

	rsp.OkRspWithData(c, &status)
}

// GetConfig reports what is configured without ever returning the file:
// it holds the host's private key.
func (s *Service) GetConfig(c *gin.Context) {
	var rsp proto.Response

	data := proto.GetNebulaConfigRsp{}
	if summary, err := readSummary(); err == nil {
		data.Exists = true
		data.Lighthouses = summary.Lighthouses
	}

	rsp.OkRspWithData(c, &data)
}

func (s *Service) SetConfig(c *gin.Context) {
	var req proto.SetNebulaConfigReq
	var rsp proto.Response

	if err := c.ShouldBindJSON(&req); err != nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}

	config := []byte(req.Config)
	if err := ValidateConfig(config); err != nil {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}

	if err := SaveConfig(config); err != nil {
		log.Errorf("failed to save nebula config: %s", err)
		rsp.ErrRsp(c, -1, "save failed")
		return
	}

	if isRunning() {
		if err := restart(); err != nil {
			log.Errorf("failed to restart nebula: %s", err)
			rsp.ErrRsp(c, -3, "saved, but restart failed")
			return
		}
	}

	rsp.OkRsp(c)
	log.Debugf("nebula config saved")
}

func (s *Service) Start(c *gin.Context) {
	var rsp proto.Response

	if err := start(); err != nil {
		log.Errorf("failed to start nebula: %s", err)
		rsp.ErrRsp(c, -1, "start failed")
		return
	}

	rsp.OkRsp(c)
}

func (s *Service) Stop(c *gin.Context) {
	var rsp proto.Response

	if err := stop(); err != nil {
		log.Errorf("failed to stop nebula: %s", err)
		rsp.ErrRsp(c, -1, "stop failed")
		return
	}

	rsp.OkRsp(c)
}

func (s *Service) Restart(c *gin.Context) {
	var rsp proto.Response

	if err := restart(); err != nil {
		log.Errorf("failed to restart nebula: %s", err)
		rsp.ErrRsp(c, -1, "restart failed")
		return
	}

	rsp.OkRsp(c)
}

func (s *Service) SetAutostart(c *gin.Context) {
	var req proto.SetNebulaAutostartReq
	var rsp proto.Response

	if err := c.ShouldBindJSON(&req); err != nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}

	var err error
	if req.Enabled {
		err = enableAutostart()
	} else {
		err = disableAutostart()
	}
	if err != nil {
		log.Errorf("failed to set nebula autostart: %s", err)
		rsp.ErrRsp(c, -1, "operation failed")
		return
	}

	rsp.OkRsp(c)
}

func readSummary() (Summary, error) {
	b, err := os.ReadFile(ConfigPath)
	if err != nil {
		return Summary{}, err
	}
	return ParseSummary(b)
}

func version() string {
	out, err := exec.Command(NebulaPath, "-version").Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return strings.TrimPrefix(line, "Version: ")
}

func interfaceIP(dev string) string {
	iface, err := net.InterfaceByName(dev)
	if err != nil {
		return ""
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil {
			return ipNet.IP.String()
		}
	}
	return ""
}

// The page polls status every few seconds; one ping per 10 s is plenty.
var (
	pingMu     sync.Mutex
	pingHost   string
	pingAt     time.Time
	pingResult bool
)

const pingTTL = 10 * time.Second

func pingCached(host string) bool {
	pingMu.Lock()
	defer pingMu.Unlock()

	if host == pingHost && time.Since(pingAt) < pingTTL {
		return pingResult
	}

	pingResult = exec.Command("ping", "-c", "1", "-W", "2", host).Run() == nil
	pingHost = host
	pingAt = time.Now()
	return pingResult
}
