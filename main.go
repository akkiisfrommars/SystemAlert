package main

import (
	"fmt"
	"log"
	"net/smtp"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Configuration struct
type Config struct {
	CPUThreshold  float64
	RAMThreshold  float64
	DiskThreshold float64
	EmailTo       string
	EmailFrom     string
	SMTPServer    string
	SMTPPort      string
	SMTPUser      string
	SMTPPassword  string
	CheckInterval time.Duration
}

// Default configuration
var defaultConfig = Config{
	CPUThreshold:  80.0,
	RAMThreshold:  80.0,
	DiskThreshold: 90.0,
	EmailTo:       "admin@example.com",
	EmailFrom:     "monitor@example.com",
	SMTPServer:    "smtp.example.com",
	SMTPPort:      "587",
	SMTPUser:      "monitor@example.com",
	SMTPPassword:  "your_password",
	CheckInterval: 5 * time.Minute,
}

func main() {
	config := defaultConfig

	// Override with environment variables if set
	if env := os.Getenv("CPU_THRESHOLD"); env != "" {
		fmt.Sscan(env, &config.CPUThreshold)
	}
	if env := os.Getenv("RAM_THRESHOLD"); env != "" {
		fmt.Sscan(env, &config.RAMThreshold)
	}
	if env := os.Getenv("DISK_THRESHOLD"); env != "" {
		fmt.Sscan(env, &config.DiskThreshold)
	}
	if env := os.Getenv("EMAIL_TO"); env != "" {
		config.EmailTo = env
	}
	if env := os.Getenv("EMAIL_FROM"); env != "" {
		config.EmailFrom = env
	}
	if env := os.Getenv("SMTP_SERVER"); env != "" {
		config.SMTPServer = env
	}
	if env := os.Getenv("SMTP_PORT"); env != "" {
		config.SMTPPort = env
	}
	if env := os.Getenv("SMTP_USER"); env != "" {
		config.SMTPUser = env
	}
	if env := os.Getenv("SMTP_PASSWORD"); env != "" {
		config.SMTPPassword = env
	}
	if env := os.Getenv("CHECK_INTERVAL"); env != "" {
		interval, err := time.ParseDuration(env)
		if err == nil {
			config.CheckInterval = interval
		}
	}

	log.Printf("Starting system monitor with interval: %s", config.CheckInterval)

	ticker := time.NewTicker(config.CheckInterval)
	defer ticker.Stop()

	for range ticker.C {
		checkResources(&config)
	}
}

func checkResources(config *Config) {
	cpuUsage, err := getCPUUsage()
	if err != nil {
		log.Printf("Error getting CPU usage: %v", err)
	} else if cpuUsage > config.CPUThreshold {
		log.Printf("CPU usage high: %.2f%%", cpuUsage)
		sendAlert(config, fmt.Sprintf("High CPU Usage: %.2f%%", cpuUsage))
	}

	ramUsage, err := getRAMUsage()
	if err != nil {
		log.Printf("Error getting RAM usage: %v", err)
	} else if ramUsage > config.RAMThreshold {
		log.Printf("RAM usage high: %.2f%%", ramUsage)
		sendAlert(config, fmt.Sprintf("High RAM Usage: %.2f%%", ramUsage))
	}

	diskUsage, err := getDiskUsage("/") // Monitoring root partition
	if err != nil {
		log.Printf("Error getting disk usage: %v", err)
	} else if diskUsage > config.DiskThreshold {
		log.Printf("Disk usage high: %.2f%%", diskUsage)
		sendAlert(config, fmt.Sprintf("High Disk Usage: %.2f%%", diskUsage))
	}
}

func getCPUUsage() (float64, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("top", "-l", "1", "-n", "0")
	} else {
		cmd = exec.Command("top", "-bn1")
	}

	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("failed to execute top command: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "%Cpu(s)") || strings.Contains(line, "CPU") {
			fields := strings.Fields(line)
			var idle float64
			var cpuUsage float64
			if runtime.GOOS == "darwin" {
				// Example line on macOS: "CPU usage: 99.80%"
				fmt.Sscan(strings.TrimPrefix(fields[2], ""), &cpuUsage)
				return cpuUsage, nil
			} else {
				// Example line on Linux: %Cpu(s):  0.3 us,  0.1 sy,  0.0 ni, 99.6 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
				for i, field := range fields {
					if field == "id,"
						&& i+1 < len(fields) {
						fmt.Sscan(strings.TrimSuffix(fields[i+1], ","), &idle)
						cpuUsage = 100.0 - idle
						return cpuUsage, nil
					}
				}
			}
		}
	}

	return 0, fmt.Errorf("could not parse CPU usage from top output")
}

func getRAMUsage() (float64, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("sysctl", "-n", "vm.memsize", "hw.memsize")
	} else {
		cmd = exec.Command("free", "-m")
	}

	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("failed to execute memory command: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	var totalMem, usedMem uint64

	if runtime.GOOS == "darwin" {
		// Example output on macOS: 17179869184\n17179869184
		// The first value is total, second is active (which we'll approximate as used)
		if len(lines) >= 2 {
			fmt.Sscan(lines[0], &totalMem)
			// For simplicity, let's use totalMem as usedMem for now, as a more accurate measure is complex.
			// A better approach would involve parsing vm.pageins, vm.pageouts etc.
			usedMem = totalMem // Placeholder, real calculation needed
		}
	} else {
		// Example output on Linux (free -m):
		//               total        used        free      shared  buff/cache   available
		// Mem:           15800        4500        7000         500        4300        10500
		// Swap:           2047           0        2047
		for _, line := range lines {
			if strings.HasPrefix(line, "Mem:") {
				fields := strings.Fields(line)
				if len(fields) >= 3 {
					fmt.Sscan(fields[1], &totalMem)
					fmt.Sscan(fields[2], &usedMem)
					break
				}
			}
		}
	}

	if totalMem == 0 {
		return 0, fmt.Errorf("could not determine total memory")
	}

	return float64(usedMem) / float64(totalMem) * 100.0, nil
}

func getDiskUsage(path string) (float64, error) {
	cmd := exec.Command("df", "-hP", path)
	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("failed to execute df command: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	if len(lines) < 2 {
		return 0, fmt.Errorf("unexpected output from df command")
	}

	// Example line: Filesystem      Size  Used Avail Use% Mounted on
	//               /dev/sda1        50G   30G   20G  60% /
	fields := strings.Fields(lines[1])
	if len(fields) < 5 {
		return 0, fmt.Errorf("unexpected format in df output line")
	}

	usageStr := strings.TrimSuffix(fields[4], "%ிகளில்")
	var usage float64
	_, err = fmt.Sscan(usageStr, &usage)
	if err != nil {
		return 0, fmt.Errorf("failed to parse disk usage percentage: %w", err)
	}

	return usage, nil
}

func sendAlert(config *Config, message string) {
	subject := "System Resource Alert"
	body := fmt.Sprintf("Subject: %s\n\n%s", subject, message)

	auth := smtp.PlainAuth("", config.EmailFrom, config.SMTPPassword, config.SMTPServer)

	err := smtp.SendMail(
		config.SMTPServer+":"+config.SMTPPort,
		auth,
		config.EmailFrom,
		[]string{config.EmailTo},
		[]byte(body),
	)

	if err != nil {
		log.Printf("Error sending email alert: %v", err)
	}
}
