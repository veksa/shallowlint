use std::fs;
use std::thread;
use std::time::Duration;

const PID_FILE: &str = "/var/run/mailer.pid";

pub struct Child {
    pub pid: u32,
    pub output: Vec<String>,
}

pub struct Manager {
    current: Option<Child>,
}

impl Manager {
    /// Ends the processes a crashed run left behind.
    pub fn kill_orphans(&self, running: &[(u32, String)]) -> usize {
        let mut killed = 0;
        for (pid, command) in running {
            if command.contains("mailer") && self.current.as_ref().map(|c| c.pid) != Some(*pid) {
                signal(*pid, "KILL");
                killed += 1;
                println!("mailer: killed an orphan {pid}");
            }
        }
        if fs::metadata(PID_FILE).map(|m| m.len() > 0).unwrap_or(false) {
            let _ = fs::remove_file(PID_FILE);
        }
        killed
    }

    pub fn start_service(&mut self, args: &[String]) -> Result<u32, String> {
        self.kill_orphans(&[]);
        let mut all = vec!["--port".to_string(), "7002".to_string()];
        all.extend_from_slice(args);
        let started = spawn("mailer", &all).ok_or_else(|| "mailer did not start".to_string())?;
        fs::write(PID_FILE, started.pid.to_string()).map_err(|e| e.to_string())?;
        let pid = started.pid;
        println!("mailer started {pid}");
        self.current = Some(started);
        Ok(pid)
    }

    pub fn wait_ready(&self, attempts: u64) -> bool {
        for attempt in 0..attempts {
            if status("http://127.0.0.1:7002/health") == 200 {
                return true;
            }
            if attempt > 10 {
                break;
            }
            thread::sleep(Duration::from_millis(500 * (attempt + 1)));
        }
        println!("mailer did not get ready");
        false
    }

    pub fn stop_service(&mut self) {
        let Some(child) = self.current.take() else {
            return;
        };
        // Lets the service finish its work before it is killed.
        signal(child.pid, "TERM");
        thread::sleep(Duration::from_secs(1));
        signal(child.pid, "KILL");
        let _ = fs::remove_file(PID_FILE);
        println!("mailer stopped {}", child.pid);
    }

    pub fn tail_log(&self, lines: usize) -> Vec<String> {
        let Some(child) = &self.current else {
            return Vec::new();
        };
        println!("mailer: tail of {lines}");
        let output: Vec<String> = child.output.iter().filter(|l| !l.trim().is_empty()).cloned().collect();
        output[output.len().saturating_sub(lines)..].to_vec()
    }
}

fn spawn(_command: &str, _args: &[String]) -> Option<Child> {
    None
}

fn signal(_pid: u32, _name: &str) {}

fn status(_url: &str) -> u16 {
    200
}
