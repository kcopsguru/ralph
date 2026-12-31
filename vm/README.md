# Ralph in a VM

Run Ralph with Claude Code or Pi inside a Multipass VM on a Mac (Apple Silicon). API keys never enter the VM: a
proxy on the Mac adds the real key to each request, and the VM only holds the dummy key `via-proxy`.

## Files

| File                       | Purpose                                                                          |
| -------------------------- | -------------------------------------------------------------------------------- |
| `vm/create-vm.sh`          | Create a VM, add its SSH alias, copy the agent config files                      |
| `vm/remove-vm.sh`          | Delete a VM with its snapshots, SSH alias and known host key (keeps the SSH key) |
| `vm/ralph-cloud-init.yaml` | VM baseline: Node, Claude Code, Pi, agent-browser + Chrome, Nix + devenv, Docker + k3d |
| `vm/sync-config.sh`        | Copy `vm/home/` into a VM                                                        |
| `vm/home/`                 | Agent config files for the VM, at their paths under `~`                          |
| `vm/proxy.sh`              | Run the API-key proxy (Caddy) for each provider whose key is set                 |
| `vm/Caddyfile`             | Proxy config used by `vm/proxy.sh`                                               |
| `vm/doctor.sh`             | Check a VM (read-only); optionally test the agents through the proxy             |
| `vm/ralph-vm.sh`           | Ralph's `init`, `loop`, `merge`, `drop` with the loop in a VM; `status`, `attach`, `sync`, `stop` |
| `.env.sample`              | Template for a project's `.ralph/.env`                                           |
| `models.env`               | Model aliases (`opus`, `sonnet`, `haiku`, …) for each provider                   |

Every script prints its options when run without arguments or with `-h`.

## Requirements

```bash
brew install multipass caddy jq
```

On a non-admin macOS account, allow Multipass once:

```bash
su <admin-user> -c 'sudo multipass set local.passphrase'   # as the admin
multipass authenticate                                      # as yourself, without sudo
```

## 1. Create a VM

```bash
vm/create-vm.sh --name ralph
```

| Option            | Default                                                                   |
| ----------------- | ------------------------------------------------------------------------- |
| `--name <name>`   | required; also the SSH alias (`ssh <name>`)                               |
| `--image <image>` | `26.04`                                                                   |
| `--key <path>`    | private key (`<path>.pub` must exist); default: a new `~/.ssh/multipass_<random>` |
| `--cpus <n>`      | `4`                                                                       |
| `--memory <size>` | `16G`                                                                     |
| `--disk <size>`   | `80G` (can only grow later)                                               |

The script waits for the setup to finish (10–20 minutes). To watch its progress (optional), in another terminal:
`multipass exec <name> -- tail -f /var/log/cloud-init-output.log`.

Save a clean snapshot:

```bash
multipass stop ralph && multipass snapshot ralph --name baseline && multipass start ralph
```

## 2. Start the proxy

Run it in its own terminal and keep it open; Ctrl-C cuts the VMs off. It serves every provider whose key is set in
that terminal, for all VMs on the Mac; each loop picks one with `ralph-vm.sh loop --provider`.

```bash
read -rs RALPH_ANTHROPIC_KEY && export RALPH_ANTHROPIC_KEY     # paste the key (not echoed)
read -rs RALPH_OPENROUTER_KEY && export RALPH_OPENROUTER_KEY   # either key, or both
vm/proxy.sh                                                    # anthropic on :4001, openrouter on :4002
```

`vm/proxy.sh anthropic` or `vm/proxy.sh openrouter` serves only that provider; the other key is not passed to the
proxy.

Or load the key from the macOS Keychain:

```bash
security add-generic-password -s ralph-openrouter -a "$USER" -w      # once; prompts for the key
export RALPH_OPENROUTER_KEY="$(security find-generic-password -s ralph-openrouter -w)"
```

Never put keys in `.env` or other files. Start a VM first: the proxy listens on the Mac's Multipass network address,
which exists only while a VM runs (`vm/proxy.sh` stops with "No running VM" otherwise).

## 3. Check the VM

```bash
vm/doctor.sh --vm ralph                          # baseline, config files, tools, browser, proxy
vm/doctor.sh --vm ralph --provider openrouter    # also send a test prompt through Claude Code and Pi
```

The test prompt uses `sonnet`; change it with `--model <alias or id>` (see Choosing the model).
The doctor changes nothing; it prints the command that fixes a failed check.

## Agent config files

`vm/home/` holds the VM's `~/.claude/settings.json`, `~/.pi/agent/settings.json` and `~/.pi/agent/models.json`.
`vm/create-vm.sh` copies them. After editing them, copy them again:

```bash
vm/sync-config.sh --vm ralph
```

- The copy replaces the VM's files: edit them here, not in the VM.
- `__PROXY__` becomes the proxy address.
- To add a file, put it in `vm/home/` at its path under `~`.
- No secrets or provider settings. The script refuses `ANTHROPIC_*`, `apiKeyHelper`, API keys, and any `apiKey`
  other than `via-proxy`.

## Project settings

Copy the template into the project and keep the lines you need. Settings only, never secrets.

```bash
cp ~/src/agent/ralph/.env.sample <project>/.ralph/.env      # the main clone; applies to all its worktrees
```

| Setting                        | Values                                                      |
| ------------------------------ | ----------------------------------------------------------- |
| `RALPH_TOOL`                   | `claude` or `pi`                                            |
| `RALPH_CODE_MODEL`             | model for the coding loop (see below)                       |
| `RALPH_MODEL_<PROVIDER>_<ALIAS>` | override or add a model alias from `models.env`           |
| `RALPH_SHELL`                  | command to run the loop in, e.g. `"devenv shell --"`        |
| `CLAUDE_ARGS`, `PI_ARGS`       | extra arguments for every `claude` / `pi` call              |

Priority: command-line options > shell variables > `.ralph/.env` > defaults.

## Choosing the model

Set the project default in `.ralph/.env`:

```bash
RALPH_CODE_MODEL=sonnet
```

Override it for one run with `--model`:

```bash
ralph-vm.sh loop --tool pi --provider openrouter --model opus
```

Aliases are defined in `models.env` in the ralph repo, one line per provider and alias:

```bash
RALPH_MODEL_ANTHROPIC_SONNET=claude-sonnet-5-5
RALPH_MODEL_OPENROUTER_SONNET=anthropic/claude-sonnet-5.5
RALPH_MODEL_OPENROUTER_KIMI=moonshotai/kimi-k2      # adds --model kimi
```

- `ralph.sh` and `vm/doctor.sh` read it; edit it when new models come out.
- A project's `.ralph/.env` can override single entries.
- A name without an entry is used as the model ID. List Pi's IDs: `ssh ralph 'pi --list-models openrouter'`.
- Pi needs a model; Claude Code falls back to its own default.
- With OpenRouter, the `opus`/`sonnet`/`haiku` entries also set Claude Code's own aliases.

## Running Ralph in the VM

`vm/ralph-vm.sh` has the same `init`, `loop`, `merge` and `drop` commands as `ralph.sh`, with the loop in a VM, plus
`status`, `attach`, `sync` and `stop`. Put `vm/` on your `PATH` (see the main README).

```bash
ralph-vm.sh init --branch ralph/demo --plan docs/prd-demo.md     # main clone → creates ../<repo>-ralph-demo
cd ../<repo>-ralph-demo                                          # prd-json skill fills in the stories
ralph-vm.sh loop --vm ralph --provider anthropic --tool claude --model sonnet
ralph-vm.sh status                                               # loop running?, stories, end of ralph.log
ralph-vm.sh attach                                               # watch it; detach with Ctrl-b d
ralph-vm.sh sync                                                 # commits and .ralph/ back into the worktree
ralph-vm.sh stop                                                 # stop the loop
ralph-vm.sh merge                                                # after the PR is merged
ralph-vm.sh drop                                                 # or: throw the feature away (no archive)
```

Run every command but `init` in the feature's worktree on the host.

`loop` hands the worktree over to the VM and starts `ralph.sh loop` there in tmux:

1. The same checks as `ralph.sh loop` (worktree, `prd.json`, plan, no uncommitted changes, stories left).
2. The VM: `--vm`, else the feature's VM in `.ralph/vm`, else `ralph`. A feature always runs in the same VM
   (`--vm` with another VM stops). `--provider` is required, and the proxy must serve it. The VM must run, the
   main clone must have `user.name` / `user.email`, and the VM must have no results you haven't pulled (`.ralph/`
   changed in the VM since the last hand-over or `sync`).
3. Pushes the branch to `incoming/<branch>` in the relay repo `~/work/<repo>.git` (git remote `ralph-vm-<vm>` in
   the main clone), then creates the VM's worktree `~/work/<repo>-<slug>` or fast-forwards it.
4. Copies `.ralph/` (without `.env`), the ralph repo and the skills for `--tool` into the VM; runs
   `vm/sync-config.sh`.
5. Starts tmux session `ralph-<repo>-<slug>` with the main clone's `.ralph/.env` entries, your git identity and
   `RALPH_PROXY`, in `RALPH_SHELL` if set. The loop writes `.ralph/ralph.log` in the VM.

| Name                       | Value                                                     |
| -------------------------- | --------------------------------------------------------- |
| Relay repo (VM)            | `~/work/<repo>.git`                                       |
| Agent worktree (VM)        | `~/work/<repo>-<slug>`                                    |
| tmux session (VM)          | `ralph-<repo>-<slug>`                                     |
| Git remote (main clone)    | `ralph-vm-<vm>` → `<vm>:/home/ubuntu/work/<repo>.git`     |
| Feature's VM               | `.ralph/vm` in the worktree, written by the first `loop`  |

`sync` fetches the VM's commits and fast-forwards the worktree, and copies the VM's `.ralph/` into it. Run it when the
loop has finished; while it runs, `sync` works but says to sync again later. If you committed in the worktree after
the hand-over, `sync` stops: hand your commits over with `loop`.

`merge` stops while the VM loop runs (`stop` it first) or when the feature's VM is stopped (`multipass start`).
Otherwise it syncs first, then removes the VM's worktree and branches with the feature, and the git remote when no
other worktree in the VM uses it. If the VM no longer exists, it skips the VM steps. `drop` does the same without
`sync` and without archiving.

Several features can run at once, each in its own tmux session, in one VM or in several. Mind the VM's CPU and
memory; with devenv services, run one worktree at a time.

## Managing VMs

```bash
multipass list                                        # VMs and their state
multipass stop ralph && multipass start ralph
multipass set local.ralph.memory=24G                  # also cpus, disk; VM stopped
multipass restore --destructive ralph.baseline        # back to the snapshot; VM stopped
```

## Removing a VM

```bash
vm/remove-vm.sh --name ralph          # lists what it removes, then asks
vm/remove-vm.sh --name ralph --yes    # no question
```

- Deletes the VM and its snapshots, its `Host ralph` entry in `~/.ssh/config` (backup: `~/.ssh/config.bak`) and
  its known host key.
- Keeps the SSH key file: other VMs may use it. Reuse it with `vm/create-vm.sh --name <name> --key <path>`.
- Cleans up whatever is left if the VM or the `Host` entry is already gone.

## Troubleshooting

| Symptom                                                    | Fix                                                                 |
| ---------------------------------------------------------- | ------------------------------------------------------------------- |
| `multipass socket access denied`                           | See Requirements                                                    |
| `Cryptographic functions must be set…` from `multipass info` | Wait: the VM is still booting                                     |
| `docker` needs sudo right after setup                      | `ssh -O exit ralph`, then reconnect                                 |
| OpenRouter `401 Missing Authentication header`             | The proxy terminal has no key set; restart `vm/proxy.sh` with it    |
| Doctor: config file `missing` or `differs`                 | `vm/sync-config.sh --vm ralph`                                      |
