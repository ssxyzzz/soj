package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const maxClip = 256 << 10

type request struct {
	Voice string  `json:"voice"`
	Text  string  `json:"text"`
	Speed float64 `json:"speed"`
}

// One model per web process. Restart on a broken pipe, unexpected output or timeout.
// The judge doesn't start a model and the child doesn't inherit application secrets.
type process struct {
	path   string
	cmd    *exec.Cmd
	input  io.WriteCloser
	output io.ReadCloser
}

func (p *process) close() {
	if p.cmd != nil {
		_ = p.input.Close()
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
		p.cmd = nil
	}
}

func (p *process) start() error {
	if _, err := exec.LookPath("opusenc"); err != nil {
		return err
	}
	if _, err := exec.LookPath("node"); err != nil {
		return err
	}
	cmd := exec.Command("nice", "-n", "15", "node", "--max-old-space-size=128", filepath.Join(p.path, "worker.mjs"))
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LD_LIBRARY_PATH=" + os.Getenv("LD_LIBRARY_PATH")}
	cmd.WaitDelay = time.Second
	var err error
	if p.input, err = cmd.StdinPipe(); err != nil {
		return err
	}
	if p.output, err = cmd.StdoutPipe(); err != nil {
		_ = p.input.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		_ = p.input.Close()
		_ = p.output.Close()
		return err
	}
	p.cmd = cmd
	return nil
}

func (p *process) synth(ctx context.Context, req request) ([]byte, error) {
	if p.cmd == nil {
		if err := p.start(); err != nil {
			return nil, err
		}
	}
	proc := p.cmd.Process
	interrupt := context.AfterFunc(ctx, func() { _ = proc.Kill() })
	defer interrupt()
	if err := json.NewEncoder(p.input).Encode(req); err != nil {
		p.close()
		return nil, err
	}
	var size uint32
	if err := binary.Read(p.output, binary.BigEndian, &size); err != nil {
		p.close()
		return nil, err
	}
	if size == 0 {
		return nil, errors.New("speech rejected by encoder")
	}
	if size > maxClip {
		p.close()
		return nil, errors.New("speech response too large")
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(p.output, data); err != nil {
		p.close()
		return nil, err
	}
	if !bytes.HasPrefix(data, []byte("OggS")) {
		p.close()
		return nil, errors.New("invalid Opus container")
	}
	return data, nil
}
