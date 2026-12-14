# Helwan Shooter

**Part of Helwan Linux**

> **Development Status: Work in Progress**
>
> Helwan Shooter is currently under active development. Features, gameplay, and other aspects of the game may change as development continues.

Helwan Shooter is a mouse-aim arcade target-shooting game written in Go using Ebiten 2.8.8. It supports Linux and Windows.

## Gameplay

- 50 stages across 10 worlds, each with its own look, ambient effects and mechanics.
- Multiple waves per stage, plus a boss fight at the end of every world.
- Bosses have a glowing core: armor deflects shots, the core takes damage. Bosses enrage at half health and call reinforcements.
- Target types: normal, bonus, armored, fast, fading, ammo, hazard, **freeze** (stops time) and **bomb** (chain-clears nearby targets).
- Hazards can be dodged: clear every other target and they vanish for a bonus.
- Perfect center shots, combo multipliers, wave time bonuses and supply drops.
- Survival mode with ramping difficulty, bonus time and extra lives.
- Three-star results, best scores, 9 achievements, per-player profiles and a local leaderboard.

## Controls

| Action | Control |
|---|---|
| Aim | Move the mouse |
| Shoot | Left mouse button |
| Pause / back | `Escape` |
| Fullscreen | `F11` |
| Confirm on result / game over screens | `Enter` |

## Requirements

- Go 1.23 or newer.
- Internet access for the first build so Go can download Ebiten and its dependencies.

## Run from Source

Run the following commands from the project directory:

```sh
go mod tidy
go run ./cmd/helwan-shooter
```

## Build on Linux

```sh
go build -o HelwanShooter ./cmd/helwan-shooter
```

Run the game:

```sh
./HelwanShooter
```

## Build on Windows

Run this command in PowerShell or Command Prompt from the project directory:

```powershell
go build -o HelwanShooter.exe ./cmd/helwan-shooter
```

Then launch `HelwanShooter.exe`.

## Saved Progress

Game progress is stored in `progress.json` under the `HelwanShooter` directory within the operating system's user configuration directory.

## Development

Helwan Shooter is a work in progress. The project is still being developed, and improvements, fixes, and new features may be introduced in future updates.

**Part of Helwan Linux — Arch Power, Helwan Simplicity.**


## License

Helwan Shooter is distributed under the Helwan Source-Available License (HSAL) Version 1.0.

The source code is available for reading, learning, modification, and non-commercial redistribution, subject to the terms of the `LICENSE` file.

Commercial use requires prior written permission from the copyright holder.

Copyright (c) 2026 Saeed Badreldin.

See the [LICENSE](LICENSE) file for the complete license terms.

