# 01. Server setup

## Machine

| | |
|---|---|
| Provider | Google Cloud, VM `kronk`, us-central1 |
| Type | g2-standard-8 |
| GPU | 1x NVIDIA L4, 24 GB, 72 W power limit |
| RAM | 31 GB |
| Disk | 193 GB |
| OS | Ubuntu 26.04 |
| Login | SSH key `~/.ssh/gcp_yzma` |

Do not publish the public IP or the GCP project ID. Crop them from screenshots.

## Software

| Part | Version or choice | Why |
|---|---|---|
| NVIDIA driver | `nvidia-driver-595-server-open` | Supports CUDA up to 13.2 |
| CUDA toolkit | 12.4, from Ubuntu's `nvidia-cuda-toolkit` | |
| CUDA 13 runtime | `cuda-cudart-13-1`, `libcublas-13-1` from NVIDIA's repo | Needed by Kronk's CUDA 13 llama.cpp build |
| Kronk | `go install github.com/ardanlabs/kronk/cmd/kronk@latest`, data in `~/.kronk` | Libraries in `~/.kronk/libraries/linux/amd64/cuda/` |
| yzma llama.cpp libs | `--processor cuda-12`, in `~/yzma-lib` | Must match the toolkit's major version |
| Go | 1.27 (snap) | |
| Python | 3.12 in a `uv` venv at `~/go-json-tuner/.venv` | |
| Training | Unsloth, TRL, torch 2.14 (cu130) | |
| Other | tmux, nano, build-essential, cmake | tmux keeps long jobs alive when SSH drops |

`YZMA_LIB=~/yzma-lib` must be set for yzma programs.

## Problems we hit

| Problem | Cause | Fix |
|---|---|---|
| `nvidia-smi: command not found` | No driver installed | Install `nvidia-driver-595-server-open`, reboot |
| `libcudart.so.13` / `libcublas.so.13` not found | yzma libs built for CUDA 13, toolkit is 12.4 | `rm -rf ~/yzma-lib`, reinstall with `--processor cuda-12` |
| `ChatApplyTemplate` returned -1 for Gemma 4 | That function only guesses among built-in templates | Use yzma `pkg/template`, which runs the model's real Jinja template |
| `python: command not found` | Ubuntu only has `python3`. `python` exists only in the venv | `source .venv/bin/activate`, or use `python3` for small scripts |
| `go run ./evalgo` failed, no go.mod | Run from the wrong folder | Run from inside `evalgo/` with `../data/...` paths |
| `tmux: command not found` | Not installed | `sudo apt install tmux` |
| `duplicate session: gpu` | Old session still running | `tmux kill-session -t gpu` |
| `sessions should be nested with care` | Already inside tmux | No action needed. Check with `tmux display-message -p '#S'` |
| Kronk `kronk devices` showed only the CPU, `GPU offload supported: false` | Kronk downloads the CUDA 13 llama.cpp build (b12283). `libcudart.so.13` and `libcublas.so.13` were missing. Kronk falls back to CPU silently, with no error | Add NVIDIA's `ubuntu2604` apt repo (`cuda-keyring`), then `sudo apt install cuda-cudart-13-1 libcublas-13-1`. 13.1 because the driver supports up to 13.2. Install only these two, not `cuda` or `cuda-drivers` |

| `nvidia-smi`: `Failed to initialize NVML: Driver/library version mismatch` (found 6 Dec 2026) | Ubuntu's automatic updates upgraded the NVIDIA packages from 595.91 to 595.112 on 4 Dec while the old kernel module stayed loaded. Every GPU program started after that could not use the GPU. Kronk, restarted on 5 Dec, silently ran on the CPU and sized the 7B to a 4,096-token context | Reboot the VM (`sudo reboot`). Consider `sudo apt-mark hold` on the `*nvidia*-595-server` packages so driver updates only happen with a planned reboot |
| Kronk rejected large checks: `input tokens [15736] exceed context window [4096]` | AutoTune chose a small context (on the CPU, see above) | Fixed context for the 7B in `~/.kronk/models/model_config.yaml`: `context-window: 32768`, `nseq-max: 1`. Backup in `model_config.yaml.bak-2026-12-06` |

Always run `kronk devices` before benchmarking with Kronk, and check that the L4 is listed. After any `apt` upgrade that touches NVIDIA packages, check `nvidia-smi` and reboot if needed.

## GPU logger

Start it in its own tmux session before each run, with a new file name each time (`>` overwrites):

```bash
nvidia-smi --query-gpu=timestamp,memory.used,utilization.gpu,power.draw,temperature.gpu --format=csv -l 5 > ~/go-json-tuner/gpu_<run>.csv
```

Summarize with `python3 ~/go-json-tuner/gpu_summary.py ~/go-json-tuner/gpu_<run>.csv` (see [scripts/gpu_summary.py](scripts/gpu_summary.py)).
