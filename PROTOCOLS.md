# Supported Protocols

**go-gamedig** implements **26** query protocols in pure Go with zero external dependencies. Any protocol can be invoked directly by passing `protocol-<name>` as `QueryOptions.Type` (or `--type protocol-<name>` in the CLI).

| Protocol Name | Direct Selector | Transport | Default Port | Extra Options | Notes |
| :--- | :--- | :---: | :---: | :--- | :--- |
| `ase` | `protocol-ase` | UDP | `22126` | — | All-Seeing Eye (`EYE1`), bitmask player fields |
| `battlefield` | `protocol-battlefield` | TCP | `47200` | — | EA/DICE Frostbite (`serverInfo`, `version`, `listPlayers`) |
| `discord` | `protocol-discord` | HTTPS | — | `guildId`, `apiBase` | Discord Guild Widget JSON API (`Extra["guildId"]` required) |
| `doom3` | `protocol-doom3` | UDP | `27666` | — | id Tech 4 (`getInfo`/`infoResponse`), Quake 4, ETQW |
| `fivem` | `protocol-fivem` | UDP + HTTP | `30120` | `httpBase` | CitizenFX `getinfo` + `/info.json` & `/players.json` |
| `gamespy1` | `protocol-gamespy1` | UDP | `23000` | — | `\status\xserverquery` with multi-packet `\queryid\` assembly |
| `gamespy2` | `protocol-gamespy2` | UDP | `23000` | — | Binary info, players, and teams queries |
| `gamespy3` | `protocol-gamespy3` | UDP | `25565` | — | Challenge handshake + `splitnum\0` multi-packet assembly |
| `goldsrc` | `protocol-goldsrc` | UDP | `27015` | — | Legacy GoldSrc `details`/`players` queries |
| `minecraft` | `protocol-minecraft` | TCP + UDP | `25565` | `skipSRV` | Unified meta-protocol (`_minecraft._tcp` SRV + Java + GameSpy3 + Bedrock) |
| `minecraftbedrock` | `protocol-minecraftbedrock` | UDP | `19132` | — | RakNet Unconnected Ping (`0x01` -> `0x1c`) |
| `minecraftvanilla` | `protocol-minecraftvanilla` | TCP | `25565` | — | Java Edition Server List Ping (SLP) + MOTD tree flattening |
| `mumbleping` | `protocol-mumbleping` | UDP | `64738` | — | 12-byte ping / 24-byte big-endian response |
| `omp` | `protocol-omp` | UDP | `7777` | — | open.mp (`SAMP` header with `'c'` player list) |
| `palworld` | `protocol-palworld` | HTTP | `8212` | `username`, `password`, `httpBase` | Palworld REST API `/v1/api/*` with HTTP Basic auth |
| `quake1` | `protocol-quake1` | UDP | `27500` | — | QuakeWorld `status` query |
| `quake2` | `protocol-quake2` | UDP | `27910` | — | Quake 2 `status` query |
| `quake3` | `protocol-quake3` | UDP | `27960` | — | Quake 3 `getstatus` with `^` color stripping |
| `samp` | `protocol-samp` | UDP | `7777` | — | SA-MP info (`i`), rules (`r`), and players (`d`) |
| `teamspeak3` | `protocol-teamspeak3` | TCP | `9987` (query `10011`) | `queryPort` | TeamSpeak 3 ServerQuery (`use`, `serverinfo`, `clientlist`, `channellist`) |
| `terraria` | `protocol-terraria` | HTTP | `7878` | `token`, `httpBase` | TShock `/v2/server/status` REST endpoint |
| `unreal2` | `protocol-unreal2` | UDP | `7778` | — | Unreal Engine 2 info, rules, players, UCS-2 & Killing Floor support |
| `valve` | `protocol-valve` | UDP | `27015` | — | Source/GoldSrc A2S (`A2S_INFO`, challenge `0x41`, `A2S_PLAYER`, `A2S_RULES`, split + bzip2) |
| `vcmp` | `protocol-vcmp` | UDP | `8192` | — | Vice City Multiplayer (`VCMP` / `MP04`) |
| `warsow` | `protocol-warsow` | UDP | `44400` | — | Quake 3 variant (`getstatus`) |
| `xonotic` | `protocol-xonotic` | UDP | `26000` | — | Quake 3 variant (`getstatus`) |
