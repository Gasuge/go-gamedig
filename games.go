package gamedig

import (
	"sort"
	"strings"
	"sync"

	"github.com/Gasuge/go-gamedig/protocol"
)

// GameDef describes a supported game or voice service and how to resolve its
// query protocol and default ports.
type GameDef struct {
	// ID is the canonical lowercase game identifier (e.g. "minecraft", "tf2", "cs2").
	ID string
	// Name is the human-readable game or service title.
	Name string
	// ReleaseYear is the game's release year when known (0 if N/A).
	ReleaseYear int
	// Protocol is the name of the protocol in package protocol (e.g. "valve").
	Protocol string
	// Port is the default game connection port (0 if unspecified).
	Port uint16
	// PortQuery is the explicit default query port if different from Port.
	PortQuery uint16
	// PortQueryOffset is added to the game port when PortQuery is zero (e.g. +1 for Ark/DayZ variants).
	PortQueryOffset int
	// Aliases holds legacy or shorthand identifiers (such as node-gamedig old_id values).
	Aliases []string
}

var (
	gameRegistryMu sync.RWMutex
	gameByID       = map[string]GameDef{}
	gameAliases    = map[string]string{}
)

func init() {
	for _, def := range builtinGames {
		registerGameLocked(def)
	}
}

func registerGameLocked(def GameDef) {
	id := strings.ToLower(strings.TrimSpace(def.ID))
	if id == "" {
		return
	}
	def.ID = id
	def.Protocol = strings.ToLower(strings.TrimSpace(def.Protocol))
	gameByID[id] = def
	for _, alias := range def.Aliases {
		a := strings.ToLower(strings.TrimSpace(alias))
		if a != "" && a != id {
			gameAliases[a] = id
		}
	}
}

// RegisterGame adds or updates a game definition in the global registry.
// It is safe for concurrent use.
func RegisterGame(def GameDef) {
	gameRegistryMu.Lock()
	defer gameRegistryMu.Unlock()
	registerGameLocked(def)
}

// LookupGame looks up a game definition by canonical ID or alias (case-insensitive).
func LookupGame(id string) (GameDef, bool) {
	key := strings.ToLower(strings.TrimSpace(id))
	gameRegistryMu.RLock()
	defer gameRegistryMu.RUnlock()
	if def, ok := gameByID[key]; ok {
		return def, true
	}
	if canonical, ok := gameAliases[key]; ok {
		def, ok := gameByID[canonical]
		return def, ok
	}
	return GameDef{}, false
}

// Games returns all registered game definitions sorted by canonical ID.
func Games() []GameDef {
	gameRegistryMu.RLock()
	defer gameRegistryMu.RUnlock()
	out := make([]GameDef, 0, len(gameByID))
	for _, def := range gameByID {
		out = append(out, def)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// RegisterProtocol registers a custom protocol implementation in the global
// protocol registry so it can be invoked via "protocol-<name>" or via a GameDef.
func RegisterProtocol(name string, p protocol.Protocol) {
	protocol.RegisterAs(name, p)
}

// Protocols returns the sorted list of all registered protocol names.
func Protocols() []string {
	return protocol.Names()
}

var builtinGames = []GameDef{
	{ID: "abioticfactor", Name: "Abiotic Factor", ReleaseYear: 2024, Protocol: "valve", Port: 27015},
	{ID: "actionsource", Name: "Action: Source", ReleaseYear: 2019, Protocol: "valve", Port: 27015, Aliases: []string{"as"}},
	{ID: "ahl", Name: "Action Half-Life", ReleaseYear: 2009, Protocol: "valve", Port: 27015},
	{ID: "aoc", Name: "Age of Chivalry", ReleaseYear: 2007, Protocol: "valve", Port: 27015, Aliases: []string{"ageofchivalry"}},
	{ID: "aoe2", Name: "Age of Empires 2", ReleaseYear: 2009, Protocol: "ase", PortQuery: 27224},
	{ID: "alienarena", Name: "Alien Arena", ReleaseYear: 2004, Protocol: "quake2", PortQuery: 27910},
	{ID: "alienswarm", Name: "Alien Swarm", ReleaseYear: 2004, Protocol: "valve", Port: 27015},
	{ID: "ase", Name: "Ark: Survival Evolved", ReleaseYear: 2017, Protocol: "valve", Port: 7777, PortQuery: 27015, Aliases: []string{"arkse"}},
	{ID: "ats", Name: "American Truck Simulator", ReleaseYear: 2016, Protocol: "valve", Port: 27015, PortQueryOffset: 1},
	{ID: "atlas", Name: "Atlas", ReleaseYear: 2018, Protocol: "valve", Port: 5761, PortQueryOffset: 51800},
	{ID: "avorion", Name: "Avorion", ReleaseYear: 2020, Protocol: "valve", Port: 27000, PortQueryOffset: 20},
	{ID: "avp2", Name: "Aliens versus Predator 2", ReleaseYear: 2001, Protocol: "gamespy1", Port: 27888},
	{ID: "avp2010", Name: "Aliens vs. Predator 2010", ReleaseYear: 2010, Protocol: "valve", Port: 27015},
	{ID: "americasarmy", Name: "America's Army", ReleaseYear: 2002, Protocol: "gamespy2", Port: 1716, PortQueryOffset: 1},
	{ID: "americasarmy2", Name: "America's Army 2", ReleaseYear: 2003, Protocol: "gamespy2", Port: 1716, PortQueryOffset: 1},
	{ID: "americasarmy3", Name: "America's Army 3", ReleaseYear: 2009, Protocol: "valve", Port: 8777, PortQuery: 27020},
	{ID: "aapg", Name: "America's Army: Proving Grounds", ReleaseYear: 2015, Protocol: "valve", Port: 8777, PortQuery: 27020, Aliases: []string{"americasarmypg"}},
	{ID: "aaa", Name: "ARMA: Armed Assault", ReleaseYear: 2006, Protocol: "gamespy2", Port: 2302, Aliases: []string{"arma"}},
	{ID: "arma2", Name: "ARMA 2", ReleaseYear: 2009, Protocol: "valve", Port: 2302, PortQueryOffset: 1},
	{ID: "a2oa", Name: "ARMA 2: Operation Arrowhead", ReleaseYear: 2010, Protocol: "valve", Port: 2302, PortQueryOffset: 1, Aliases: []string{"arma2oa"}},
	{ID: "acwa", Name: "ARMA: Cold War Assault", ReleaseYear: 2011, Protocol: "gamespy1", Port: 2302, PortQueryOffset: 1, Aliases: []string{"armacwa"}},
	{ID: "armaresistance", Name: "ARMA: Resistance", ReleaseYear: 2011, Protocol: "gamespy1", Port: 2302, PortQueryOffset: 1, Aliases: []string{"armar"}},
	{ID: "arma3", Name: "ARMA 3", ReleaseYear: 2013, Protocol: "valve", Port: 2302, PortQueryOffset: 1},
	{ID: "armareforger", Name: "ARMA: Reforger", ReleaseYear: 2022, Protocol: "valve", Port: 2001, PortQuery: 17777, Aliases: []string{"armare"}},
	{ID: "baldursgate", Name: "Baldur's Gate", ReleaseYear: 1998, Protocol: "gamespy1", Port: 6073, PortQuery: 1470},
	{ID: "ballisticoverkill", Name: "Ballistic Overkill", ReleaseYear: 2017, Protocol: "valve", Port: 27015, PortQueryOffset: 1},
	{ID: "barotrauma", Name: "Barotrauma", ReleaseYear: 2019, Protocol: "valve", Port: 27015, PortQueryOffset: 1},
	{ID: "battalion1944", Name: "Battalion 1944", ReleaseYear: 2018, Protocol: "valve", Port: 7777, PortQueryOffset: 3, Aliases: []string{"bat1944"}},
	{ID: "battlefield1942", Name: "Battlefield 1942", ReleaseYear: 2002, Protocol: "gamespy1", Port: 14567, PortQuery: 23000, Aliases: []string{"bf1942"}},
	{ID: "battlefieldvietnam", Name: "Battlefield Vietnam", ReleaseYear: 2004, Protocol: "gamespy2", Port: 15567, PortQuery: 23000, Aliases: []string{"bfv"}},
	{ID: "battlefield2", Name: "Battlefield 2", ReleaseYear: 2005, Protocol: "gamespy3", Port: 16567, PortQuery: 29900, Aliases: []string{"bf2"}},
	{ID: "battlefield2142", Name: "Battlefield 2142", ReleaseYear: 2006, Protocol: "gamespy3", Port: 16567, PortQuery: 29900, Aliases: []string{"bf2142"}},
	{ID: "bbc2", Name: "Battlefield: Bad Company 2", ReleaseYear: 2010, Protocol: "battlefield", Port: 19567, PortQuery: 48888, Aliases: []string{"bfbc2"}},
	{ID: "battlefield3", Name: "Battlefield 3", ReleaseYear: 2011, Protocol: "battlefield", Port: 25200, PortQueryOffset: 22000, Aliases: []string{"bf3"}},
	{ID: "battlefield4", Name: "Battlefield 4", ReleaseYear: 2013, Protocol: "battlefield", Port: 25200, PortQueryOffset: 22000, Aliases: []string{"bf4"}},
	{ID: "battlefieldhardline", Name: "Battlefield Hardline", ReleaseYear: 2015, Protocol: "battlefield", Port: 25200, PortQueryOffset: 22000, Aliases: []string{"bfh"}},
	{ID: "blackmesa", Name: "Black Mesa", ReleaseYear: 2020, Protocol: "valve", Port: 27015},
	{ID: "brainbread2", Name: "BrainBread 2", ReleaseYear: 2022, Protocol: "valve", Port: 27015},
	{ID: "brainbread", Name: "BrainBread", ReleaseYear: 2007, Protocol: "valve", Port: 27015},
	{ID: "breach", Name: "Breach", ReleaseYear: 2011, Protocol: "valve", Port: 27016},
	{ID: "breed", Name: "Breed", ReleaseYear: 2004, Protocol: "gamespy2", Port: 7649},
	{ID: "brink", Name: "Brink", ReleaseYear: 2011, Protocol: "valve", PortQueryOffset: 1},
	{ID: "basedefense", Name: "Base Defense", ReleaseYear: 2017, Protocol: "valve", Port: 27015, Aliases: []string{"bd"}},
	{ID: "bladesymphony", Name: "Blade Symphony", ReleaseYear: 2014, Protocol: "valve", Port: 27015, Aliases: []string{"bs"}},
	{ID: "cbu", Name: "Clive Barker's Undying", ReleaseYear: 2002, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1},
	{ID: "cod", Name: "Call of Duty", ReleaseYear: 2003, Protocol: "quake3", Port: 28960},
	{ID: "coduo", Name: "Call of Duty: United Offensive", ReleaseYear: 2004, Protocol: "quake3", Port: 28960},
	{ID: "cod2", Name: "Call of Duty 2", ReleaseYear: 2005, Protocol: "quake3", Port: 28960},
	{ID: "cod3", Name: "Call of Duty 3", ReleaseYear: 2006, Protocol: "quake3", Port: 28960},
	{ID: "cod4mw", Name: "Call of Duty 4: Modern Warfare", ReleaseYear: 2007, Protocol: "quake3", Port: 28960, Aliases: []string{"cod4"}},
	{ID: "codbo3", Name: "Call of Duty: Black Ops 3", ReleaseYear: 2015, Protocol: "valve", Port: 27017},
	{ID: "codwaw", Name: "Call of Duty: World at War", ReleaseYear: 2008, Protocol: "quake3", Port: 28960},
	{ID: "codmw2", Name: "Call of Duty: Modern Warfare 2", ReleaseYear: 2009, Protocol: "quake3", Port: 28960},
	{ID: "codmw3", Name: "Call of Duty: Modern Warfare 3", ReleaseYear: 2011, Protocol: "valve", PortQueryOffset: 2},
	{ID: "coj", Name: "Call of Juarez", ReleaseYear: 2006, Protocol: "ase", PortQuery: 26000, Aliases: []string{"callofjuarez"}},
	{ID: "chaser", Name: "Chaser", ReleaseYear: 2003, Protocol: "ase", Port: 3000, PortQueryOffset: 123},
	{ID: "cmw", Name: "Chivalry: Medieval Warfare", ReleaseYear: 2012, Protocol: "valve", Port: 7777, PortQueryOffset: 2, Aliases: []string{"chivalry"}},
	{ID: "chrome", Name: "Chrome", ReleaseYear: 2003, Protocol: "ase", Port: 27015, PortQueryOffset: 123},
	{ID: "codenamecure", Name: "Codename CURE", ReleaseYear: 2017, Protocol: "valve", Port: 27015},
	{ID: "codenameeagle", Name: "Codename Eagle", ReleaseYear: 2000, Protocol: "gamespy1", PortQuery: 4711},
	{ID: "colonysurvival", Name: "Colony Survival", ReleaseYear: 2017, Protocol: "valve", Port: 27004},
	{ID: "c3db", Name: "Commandos 3: Destination Berlin", ReleaseYear: 2003, Protocol: "gamespy1", PortQuery: 6500, Aliases: []string{"commandos3"}},
	{ID: "cacr", Name: "Command and Conquer: Renegade", ReleaseYear: 2002, Protocol: "gamespy1", Port: 4848, PortQuery: 25300, Aliases: []string{"cacrenegade"}},
	{ID: "conanexiles", Name: "Conan Exiles", ReleaseYear: 2018, Protocol: "valve", Port: 7777, PortQuery: 27015},
	{ID: "contagion", Name: "Contagion", ReleaseYear: 2011, Protocol: "valve", Port: 27015},
	{ID: "contractjack", Name: "Contract J.A.C.K.", ReleaseYear: 2003, Protocol: "gamespy1", PortQuery: 27888, Aliases: []string{"contactjack"}},
	{ID: "corekeeper", Name: "Core Keeper", ReleaseYear: 2022, Protocol: "valve", Port: 1234, PortQueryOffset: 1},
	{ID: "counterstrike15", Name: "Counter-Strike 1.5", ReleaseYear: 2002, Protocol: "goldsrc", Port: 27015, Aliases: []string{"cs15"}},
	{ID: "counterstrike16", Name: "Counter-Strike 1.6", ReleaseYear: 2003, Protocol: "valve", Port: 27015, Aliases: []string{"cs16"}},
	{ID: "cscz", Name: "Counter-Strike: Condition Zero", ReleaseYear: 2004, Protocol: "valve", Port: 27015},
	{ID: "css", Name: "Counter-Strike: Source", ReleaseYear: 2004, Protocol: "valve", Port: 27015},
	{ID: "csgo", Name: "Counter-Strike: Global Offensive", ReleaseYear: 2012, Protocol: "valve", Port: 27015, Aliases: []string{"counterstrikego"}},
	{ID: "counterstrike2", Name: "Counter-Strike 2", ReleaseYear: 2023, Protocol: "valve", Port: 27015, Aliases: []string{"cs2"}},
	{ID: "creativerse", Name: "Creativerse", ReleaseYear: 2017, Protocol: "valve", Port: 26900, PortQueryOffset: 1},
	{ID: "crce", Name: "Cross Racing Championship Extreme", ReleaseYear: 2005, Protocol: "ase", Port: 12321, PortQueryOffset: 123, Aliases: []string{"crossracing"}},
	{ID: "crysis", Name: "Crysis", ReleaseYear: 2007, Protocol: "gamespy3", Port: 64087},
	{ID: "crysiswars", Name: "Crysis Wars", ReleaseYear: 2008, Protocol: "gamespy3", Port: 64100},
	{ID: "crysis2", Name: "Crysis 2", ReleaseYear: 2011, Protocol: "gamespy3", Port: 64000},
	{ID: "dab", Name: "Double Action: Boogaloo", ReleaseYear: 2014, Protocol: "valve", Port: 27015},
	{ID: "daikatana", Name: "Daikatana", ReleaseYear: 2000, Protocol: "quake2", Port: 27982, PortQueryOffset: 10},
	{ID: "dmomam", Name: "Dark Messiah of Might and Magic", ReleaseYear: 2006, Protocol: "valve", Port: 27015},
	{ID: "dhe4445", Name: "Darkest Hour: Europe '44-'45", ReleaseYear: 2008, Protocol: "unreal2", Port: 7757, PortQueryOffset: 1, Aliases: []string{"darkesthour"}},
	{ID: "dayofdragons", Name: "Day of Dragons", ReleaseYear: 2019, Protocol: "valve", Port: 7777, PortQuery: 27015},
	{ID: "dow", Name: "Days of War", ReleaseYear: 2017, Protocol: "valve", Port: 27015, Aliases: []string{"daysofwar"}},
	{ID: "dayzmod", Name: "DayZ Mod", ReleaseYear: 2013, Protocol: "valve", Port: 2302, PortQueryOffset: 1},
	{ID: "ddpt", Name: "Deadly Dozen: Pacific Theater", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 25300, Aliases: []string{"deadlydozenpt"}},
	{ID: "deerhunter2005", Name: "Deer Hunter 2005", ReleaseYear: 2004, Protocol: "gamespy2", Port: 23459, PortQuery: 34567, Aliases: []string{"dh2005"}},
	{ID: "descent3", Name: "Descent 3", ReleaseYear: 1999, Protocol: "gamespy1", Port: 2092, PortQuery: 20142},
	{ID: "deusex", Name: "Deus Ex", ReleaseYear: 2000, Protocol: "gamespy1", Port: 7791, PortQueryOffset: 1},
	{ID: "devastation", Name: "Devastation", ReleaseYear: 2003, Protocol: "unreal2", Port: 7777, PortQueryOffset: 1},
	{ID: "ddd", Name: "Dino D-Day", ReleaseYear: 2011, Protocol: "valve", Port: 27015, Aliases: []string{"dinodday"}},
	{ID: "dtr2", Name: "Dirt Track Racing 2", ReleaseYear: 2002, Protocol: "gamespy1", Port: 32240, PortQueryOffset: -100, Aliases: []string{"dirttrackracing2"}},
	{ID: "discord", Name: "Discord", ReleaseYear: 2015, Protocol: "discord"},
	{ID: "deathmatchclassic", Name: "Deathmatch Classic", ReleaseYear: 2001, Protocol: "valve", Port: 27015, Aliases: []string{"dmc"}},
	{ID: "dal", Name: "Dark and Light", ReleaseYear: 2017, Protocol: "valve", Port: 7777, PortQuery: 27015, Aliases: []string{"dnl"}},
	{ID: "dnf2001", Name: "Duke Nukem Forever 2001", ReleaseYear: 2022, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1},
	{ID: "dod", Name: "Day of Defeat", ReleaseYear: 2003, Protocol: "valve", Port: 27015},
	{ID: "dods", Name: "Day of Defeat: Source", ReleaseYear: 2005, Protocol: "valve", Port: 27015},
	{ID: "doi", Name: "Day of Infamy", ReleaseYear: 2017, Protocol: "valve", Port: 27015},
	{ID: "doom3", Name: "Doom 3", ReleaseYear: 2004, Protocol: "doom3", Port: 27666},
	{ID: "dota2", Name: "Dota 2", ReleaseYear: 2013, Protocol: "valve", Port: 27015},
	{ID: "dootf", Name: "Drakan: Order of the Flame", ReleaseYear: 1999, Protocol: "gamespy1", Port: 27045, PortQueryOffset: 1, Aliases: []string{"drakan"}},
	{ID: "dst", Name: "Don't Starve Together", ReleaseYear: 2016, Protocol: "valve", Port: 10999, PortQuery: 27016},
	{ID: "dystopia", Name: "Dystopia", ReleaseYear: 2005, Protocol: "valve", Port: 27015, Aliases: []string{"dys"}},
	{ID: "empiresmod", Name: "Empires Mod", ReleaseYear: 2008, Protocol: "valve", Port: 27015, Aliases: []string{"em"}},
	{ID: "egs", Name: "Empyrion - Galactic Survival", ReleaseYear: 2015, Protocol: "valve", Port: 30000, PortQueryOffset: 1, Aliases: []string{"empyrion"}},
	{ID: "enshrouded", Name: "enshrouded", ReleaseYear: 2024, Protocol: "valve", Port: 15636, PortQuery: 15637},
	{ID: "etqw", Name: "Enemy Territory: Quake Wars", ReleaseYear: 2007, Protocol: "doom3", Port: 3074, PortQuery: 27733},
	{ID: "ets2", Name: "Euro Truck Simulator 2", ReleaseYear: 2012, Protocol: "valve", Port: 27015, PortQueryOffset: 1},
	{ID: "exfil", Name: "Exfil", ReleaseYear: 2024, Protocol: "valve", Port: 7777, PortQuery: 27015},
	{ID: "fear", Name: "F.E.A.R.", ReleaseYear: 2005, Protocol: "gamespy2", PortQuery: 27888},
	{ID: "formulaone2002", Name: "Formula One 2002", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 3297, Aliases: []string{"f12002"}},
	{ID: "f1c9902", Name: "F1 Challenge '99-'02", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 34397},
	{ID: "farcry", Name: "Far Cry", ReleaseYear: 2004, Protocol: "ase", Port: 49001, PortQueryOffset: 123},
	{ID: "farcry2", Name: "Far Cry 2", ReleaseYear: 2008, Protocol: "ase", PortQuery: 14001},
	{ID: "fof", Name: "Fistful of Frags", ReleaseYear: 2014, Protocol: "valve", Port: 27015},
	{ID: "foundry", Name: "FOUNDRY", ReleaseYear: 2024, Protocol: "valve", Port: 27015},
	{ID: "fortressforever", Name: "Fortress Forever", ReleaseYear: 2007, Protocol: "valve", Port: 27015},
	{ID: "ofcwc", Name: "Operation Flashpoint: Cold War Crisis", ReleaseYear: 2001, Protocol: "gamespy1", Port: 2302, PortQueryOffset: 1},
	{ID: "ofr", Name: "Operation Flashpoint: Resistance", ReleaseYear: 2002, Protocol: "gamespy1", Port: 2302, PortQueryOffset: 1, Aliases: []string{"flashpointresistance"}},
	{ID: "gta5f", Name: "Grand Theft Auto V - FiveM", ReleaseYear: 2013, Protocol: "fivem", Port: 30120, Aliases: []string{"fivem"}},
	{ID: "garrysmod", Name: "Garry's Mod", ReleaseYear: 2004, Protocol: "valve", Port: 27015, Aliases: []string{"gmod"}},
	{ID: "tcgraw", Name: "Tom Clancy's Ghost Recon Advanced Warfighter", ReleaseYear: 2006, Protocol: "gamespy2", PortQuery: 15250, Aliases: []string{"graw"}},
	{ID: "tcgraw2", Name: "Tom Clancy's Ghost Recon Advanced Warfighter 2", ReleaseYear: 2007, Protocol: "gamespy2", PortQuery: 16250, Aliases: []string{"graw2"}},
	{ID: "gck", Name: "Giants: Citizen Kabuto", ReleaseYear: 2000, Protocol: "gamespy1", PortQuery: 8911, Aliases: []string{"giantscitizenkabuto"}},
	{ID: "globaloperations", Name: "Global Operations", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 28672},
	{ID: "goldeneyesource", Name: "GoldenEye: Source", ReleaseYear: 2010, Protocol: "valve", Port: 27015, Aliases: []string{"ges"}},
	{ID: "gus", Name: "Gore: Ultimate Soldier", ReleaseYear: 2002, Protocol: "gamespy1", Port: 27777, PortQueryOffset: 1, Aliases: []string{"gore"}},
	{ID: "groundbreach", Name: "Ground Breach", ReleaseYear: 2018, Protocol: "valve", Port: 27015},
	{ID: "gunmanchronicles", Name: "Gunman Chronicles", ReleaseYear: 2000, Protocol: "valve", Port: 27015},
	{ID: "hld", Name: "Half-Life Deathmatch", ReleaseYear: 1998, Protocol: "valve", Port: 27015, Aliases: []string{"hldm"}},
	{ID: "hlds", Name: "Half-Life Deathmatch: Source", ReleaseYear: 2005, Protocol: "valve", Port: 27015, Aliases: []string{"hldms"}},
	{ID: "hlof", Name: "Half-Life: Opposing Force", ReleaseYear: 1999, Protocol: "valve", Port: 27015, Aliases: []string{"hlopfor"}},
	{ID: "hl2d", Name: "Half-Life 2: Deathmatch", ReleaseYear: 2004, Protocol: "valve", Port: 27015, Aliases: []string{"hl2dm"}},
	{ID: "halo", Name: "Halo", ReleaseYear: 2003, Protocol: "gamespy2", Port: 2302},
	{ID: "halo2", Name: "Halo 2", ReleaseYear: 2007, Protocol: "gamespy2", Port: 2302},
	{ID: "heretic2", Name: "Heretic II", ReleaseYear: 1998, Protocol: "gamespy1", Port: 27900, PortQueryOffset: 1},
	{ID: "thehidden", Name: "The Hidden", ReleaseYear: 2005, Protocol: "valve", Port: 27015, Aliases: []string{"hidden"}},
	{ID: "hll", Name: "Hell Let Loose", ReleaseYear: 2019, Protocol: "valve", Port: 27015},
	{ID: "hiddendangerous2", Name: "Hidden & Dangerous 2", ReleaseYear: 2003, Protocol: "gamespy1", Port: 11001, PortQueryOffset: 3, Aliases: []string{"had2"}},
	{ID: "homefront", Name: "Homefront", ReleaseYear: 2011, Protocol: "valve", Port: 27015},
	{ID: "homeworld2", Name: "Homeworld 2", ReleaseYear: 2003, Protocol: "gamespy1", PortQuery: 6500},
	{ID: "hurtworld", Name: "Hurtworld", ReleaseYear: 2015, Protocol: "valve", Port: 12871, PortQuery: 12881},
	{ID: "i2cs", Name: "IGI 2: Covert Strike", ReleaseYear: 2003, Protocol: "gamespy1", PortQuery: 26001, Aliases: []string{"igi2"}},
	{ID: "i2s", Name: "IL-2 Sturmovik", ReleaseYear: 2001, Protocol: "gamespy1", PortQuery: 21000, Aliases: []string{"il2"}},
	{ID: "icarus", Name: "Icarus", ReleaseYear: 2021, Protocol: "valve", Port: 27015},
	{ID: "insurgency", Name: "Insurgency", ReleaseYear: 2014, Protocol: "valve", Port: 27015},
	{ID: "imic", Name: "Insurgency: Modern Infantry Combat", ReleaseYear: 2007, Protocol: "valve", Port: 27015, Aliases: []string{"insurgencymic"}},
	{ID: "insurgencysandstorm", Name: "Insurgency: Sandstorm", ReleaseYear: 2018, Protocol: "valve", Port: 27015, PortQueryOffset: 1},
	{ID: "ironstorm", Name: "Iron Storm", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 3505},
	{ID: "theisle", Name: "The Isle", ReleaseYear: 2015, Protocol: "valve", Port: 7707, PortQueryOffset: 1, Aliases: []string{"isle"}},
	{ID: "jb0n", Name: "James Bond 007: Nightfire", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 6550, Aliases: []string{"jamesbondnightfire"}},
	{ID: "jc3m", Name: "Just Cause 3 - Multiplayer", ReleaseYear: 2017, Protocol: "valve", Port: 4200, PortQueryOffset: 1, Aliases: []string{"jc3mp"}},
	{ID: "killingfloor", Name: "Killing Floor", ReleaseYear: 2009, Protocol: "unreal2", Port: 7707, PortQueryOffset: 1},
	{ID: "killingfloor2", Name: "Killing Floor 2", ReleaseYear: 2016, Protocol: "valve", Port: 7777, PortQuery: 27015},
	{ID: "kloc", Name: "Kingpin: Life of Crime", ReleaseYear: 1999, Protocol: "gamespy1", Port: 31510, PortQueryOffset: -10, Aliases: []string{"kingpin"}},
	{ID: "kpctnc", Name: "Kiss: Psycho Circus: The Nightmare Child", ReleaseYear: 2000, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1, Aliases: []string{"kisspc"}},
	{ID: "kreedzclimbing", Name: "Kreedz Climbing", ReleaseYear: 2017, Protocol: "valve", Port: 27015, Aliases: []string{"kzmod"}},
	{ID: "l4d", Name: "Left 4 Dead", ReleaseYear: 2008, Protocol: "valve", Port: 27015, Aliases: []string{"left4dead"}},
	{ID: "l4d2", Name: "Left 4 Dead 2", ReleaseYear: 2009, Protocol: "valve", Port: 27015, Aliases: []string{"left4dead2"}},
	{ID: "medievalengineers", Name: "Medieval Engineers", ReleaseYear: 2015, Protocol: "valve", Port: 27015},
	{ID: "moe", Name: "Myth of Empires", ReleaseYear: 2024, Protocol: "valve", PortQuery: 12888},
	{ID: "mohaa", Name: "Medal of Honor: Allied Assault", ReleaseYear: 2002, Protocol: "gamespy1", Port: 12203, PortQueryOffset: 97},
	{ID: "mohaas", Name: "Medal of Honor: Allied Assault Spearhead", ReleaseYear: 2002, Protocol: "gamespy1", Port: 12203, PortQueryOffset: 97, Aliases: []string{"mohsh"}},
	{ID: "mohaab", Name: "Medal of Honor: Allied Assault Breakthrough", ReleaseYear: 2003, Protocol: "gamespy1", Port: 12203, PortQueryOffset: 97, Aliases: []string{"mohbt"}},
	{ID: "mohpa", Name: "Medal of Honor: Pacific Assault", ReleaseYear: 2004, Protocol: "gamespy1", Port: 13203, PortQueryOffset: 97},
	{ID: "moha", Name: "Medal of Honor: Airborne", ReleaseYear: 2007, Protocol: "gamespy1", Port: 12203, PortQueryOffset: 97, Aliases: []string{"mohab"}},
	{ID: "moh", Name: "Medal of Honor", ReleaseYear: 2010, Protocol: "battlefield", Port: 7673, PortQuery: 48888, Aliases: []string{"moh2010"}},
	{ID: "mohw", Name: "Medal of Honor: Warfighter", ReleaseYear: 2012, Protocol: "battlefield", Port: 25200, PortQueryOffset: 22000, Aliases: []string{"mohwf"}},
	{ID: "minecraft", Name: "Minecraft", ReleaseYear: 2009, Protocol: "minecraft", Port: 25565, Aliases: []string{"mc"}},
	{ID: "mbe", Name: "Minecraft: Bedrock Edition", ReleaseYear: 2011, Protocol: "minecraft", Port: 19132, Aliases: []string{"minecraftbe", "mcbe", "bedrock"}},
	{ID: "mnc", Name: "Monday Night Combat", ReleaseYear: 2011, Protocol: "valve", Port: 7777, PortQuery: 27016},
	{ID: "mordhau", Name: "Mordhau", ReleaseYear: 2019, Protocol: "valve", Port: 7777, PortQuery: 27015},
	{ID: "gtavcmta", Name: "Grand Theft Auto: Vice City - Multi Theft Auto", ReleaseYear: 2002, Protocol: "ase", Port: 22003, PortQueryOffset: 123, Aliases: []string{"mtavc"}},
	{ID: "gtasamta", Name: "Grand Theft Auto: San Andreas - Multi Theft Auto", ReleaseYear: 2004, Protocol: "ase", Port: 22003, PortQueryOffset: 123, Aliases: []string{"mtasa"}},
	{ID: "mumble", Name: "Mumble", ReleaseYear: 2005, Protocol: "mumbleping", Port: 64738},
	{ID: "nascarthunder2004", Name: "NASCAR Thunder 2004", ReleaseYear: 2003, Protocol: "gamespy2", PortQuery: 13333},
	{ID: "netpanzer", Name: "netPanzer", ReleaseYear: 2002, Protocol: "gamespy1", Port: 3030},
	{ID: "nmrih", Name: "No More Room in Hell", ReleaseYear: 2011, Protocol: "valve", Port: 27015},
	{ID: "naturalselection", Name: "Natural Selection", ReleaseYear: 2002, Protocol: "valve", Port: 27015, Aliases: []string{"ns"}},
	{ID: "naturalselection2", Name: "Natural Selection 2", ReleaseYear: 2012, Protocol: "valve", PortQueryOffset: 1, Aliases: []string{"ns2"}},
	{ID: "nfshp2", Name: "Need for Speed: Hot Pursuit 2", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 61220},
	{ID: "nab", Name: "Nerf Arena Blast", ReleaseYear: 1999, Protocol: "gamespy1", Port: 4444, PortQueryOffset: 1},
	{ID: "neverwinternights", Name: "Neverwinter Nights", ReleaseYear: 2002, Protocol: "gamespy2", PortQuery: 5121, Aliases: []string{"nwn"}},
	{ID: "neverwinternights2", Name: "Neverwinter Nights 2", ReleaseYear: 2006, Protocol: "gamespy2", Port: 5121, PortQuery: 6500, Aliases: []string{"nwn2"}},
	{ID: "nexuiz", Name: "Nexuiz", ReleaseYear: 2005, Protocol: "quake3", PortQuery: 26000},
	{ID: "nitrofamily", Name: "Nitro Family", ReleaseYear: 2004, Protocol: "gamespy1", PortQuery: 25601},
	{ID: "tonolf", Name: "The Operative: No One Lives Forever", ReleaseYear: 2000, Protocol: "gamespy1", PortQuery: 27888, Aliases: []string{"nolf"}},
	{ID: "nla", Name: "Nova-Life: Amboise", ReleaseYear: 2020, Protocol: "valve", PortQuery: 27015},
	{ID: "nolf2asihw", Name: "No One Lives Forever 2: A Spy in H.A.R.M.'s Way", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 27890, Aliases: []string{"nolf2"}},
	{ID: "nucleardawn", Name: "Nuclear Dawn", ReleaseYear: 2011, Protocol: "valve", Port: 27015},
	{ID: "ohd", Name: "Operation: Harsh Doorstop", ReleaseYear: 2023, Protocol: "valve", Port: 7777, PortQuery: 27005},
	{ID: "onset", Name: "Onset", ReleaseYear: 2019, Protocol: "valve", Port: 7777, PortQueryOffset: -1},
	{ID: "openarena", Name: "OpenArena", ReleaseYear: 2005, Protocol: "quake3", PortQuery: 27960},
	{ID: "painkiller", Name: "Painkiller", ReleaseYear: 2004, Protocol: "ase", Port: 3455, PortQueryOffset: 123},
	{ID: "palworld", Name: "Palworld", ReleaseYear: 2024, Protocol: "palworld", Port: 8212},
	{ID: "plutonium", Name: "Plutonium", ReleaseYear: 2017, Protocol: "quake3", Port: 28960},
	{ID: "pvak2", Name: "Pirates, Vikings, and Knights II", ReleaseYear: 2007, Protocol: "valve", Port: 27015, Aliases: []string{"pvkii"}},
	{ID: "pixark", Name: "PixARK", ReleaseYear: 2018, Protocol: "valve", Port: 7777, PortQuery: 27015},
	{ID: "postscriptum", Name: "Post Scriptum", ReleaseYear: 2018, Protocol: "valve", Port: 10037, Aliases: []string{"ps"}},
	{ID: "postal2", Name: "Postal 2", ReleaseYear: 2003, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1},
	{ID: "prey", Name: "Prey", ReleaseYear: 2017, Protocol: "doom3", Port: 27719},
	{ID: "pce", Name: "Primal Carnage: Extinction", ReleaseYear: 2015, Protocol: "valve", Port: 7777, PortQuery: 27015, Aliases: []string{"primalcarnage"}},
	{ID: "projectcars", Name: "Project Cars", ReleaseYear: 2015, Protocol: "valve", Port: 27015, PortQueryOffset: 1, Aliases: []string{"pc"}},
	{ID: "projectcars2", Name: "Project Cars 2", ReleaseYear: 2017, Protocol: "valve", Port: 27015, PortQueryOffset: 1, Aliases: []string{"pc2"}},
	{ID: "prb2", Name: "Project Reality: Battlefield 2", ReleaseYear: 2005, Protocol: "gamespy3", Port: 16567, PortQuery: 29900, Aliases: []string{"prbf2"}},
	{ID: "projectzomboid", Name: "Project Zomboid", ReleaseYear: 2013, Protocol: "valve", Port: 16261, Aliases: []string{"przomboid"}},
	{ID: "quake", Name: "Quake", ReleaseYear: 1996, Protocol: "quake1", Port: 27500, Aliases: []string{"quake1"}},
	{ID: "quake2", Name: "Quake 2", ReleaseYear: 1997, Protocol: "quake2", Port: 27910},
	{ID: "q3a", Name: "Quake 3: Arena", ReleaseYear: 1999, Protocol: "quake3", Port: 27960, Aliases: []string{"quake3"}},
	{ID: "quake4", Name: "Quake 4", ReleaseYear: 2005, Protocol: "doom3", Port: 28004},
	{ID: "quakelive", Name: "Quake Live", ReleaseYear: 2010, Protocol: "valve", Port: 27960},
	{ID: "rdkf", Name: "Rag Doll Kung Fu", ReleaseYear: 2005, Protocol: "valve", Port: 27015, Aliases: []string{"ragdollkungfu"}},
	{ID: "rainbowsix", Name: "Rainbow Six", ReleaseYear: 1998, Protocol: "gamespy1", PortQuery: 2348, Aliases: []string{"r6"}},
	{ID: "rs2rs", Name: "Rainbow Six 2: Rogue Spear", ReleaseYear: 1999, Protocol: "gamespy1", PortQuery: 2346, Aliases: []string{"r6roguespear"}},
	{ID: "rs3rs", Name: "Rainbow Six 3: Raven Shield", ReleaseYear: 2003, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1000, Aliases: []string{"r6ravenshield"}},
	{ID: "rallisportchallenge", Name: "RalliSport Challenge", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 17500},
	{ID: "rallymasters", Name: "Rally Masters", ReleaseYear: 2000, Protocol: "gamespy1", PortQuery: 16666},
	{ID: "redorchestra", Name: "Red Orchestra", ReleaseYear: 2018, Protocol: "unreal2", Port: 7758, PortQueryOffset: 1},
	{ID: "roo4145", Name: "Red Orchestra: Ostfront 41-45", ReleaseYear: 2006, Protocol: "gamespy1", Port: 7757, PortQueryOffset: 10, Aliases: []string{"redorchestraost"}},
	{ID: "redorchestra2", Name: "Red Orchestra 2", ReleaseYear: 2011, Protocol: "valve", Port: 7777, PortQuery: 27015},
	{ID: "redline", Name: "Redline", ReleaseYear: 2010, Protocol: "gamespy1", PortQuery: 25252},
	{ID: "rdr2r", Name: "Red Dead Redemption 2 - RedM", ReleaseYear: 2018, Protocol: "fivem", Port: 30120, Aliases: []string{"redm"}},
	{ID: "rtcw", Name: "Return to Castle Wolfenstein", ReleaseYear: 2001, Protocol: "quake3", PortQuery: 27960},
	{ID: "rfactor2", Name: "rFactor 2", ReleaseYear: 2013, Protocol: "valve", PortQuery: 64299},
	{ID: "ricochet", Name: "Ricochet", ReleaseYear: 2005, Protocol: "valve", Port: 27015},
	{ID: "ron", Name: "Rise of Nations", ReleaseYear: 2003, Protocol: "gamespy1", PortQuery: 6501, Aliases: []string{"riseofnations"}},
	{ID: "risingworld", Name: "Rising World", ReleaseYear: 2014, Protocol: "valve", Port: 4255, PortQueryOffset: -1},
	{ID: "ror2", Name: "Risk of Rain 2", ReleaseYear: 2020, Protocol: "valve", Port: 27015, PortQueryOffset: 1},
	{ID: "rs2v", Name: "Rising Storm 2: Vietnam", ReleaseYear: 2017, Protocol: "valve", Port: 27015, Aliases: []string{"rs2"}},
	{ID: "rune", Name: "Rune", ReleaseYear: 2000, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1},
	{ID: "rust", Name: "Rust", ReleaseYear: 2013, Protocol: "valve", Port: 28015},
	{ID: "gtasam", Name: "Grand Theft Auto: San Andreas Multiplayer", ReleaseYear: 2006, Protocol: "samp", Port: 7777, Aliases: []string{"samp"}},
	{ID: "spaceengineers", Name: "Space Engineers", ReleaseYear: 2019, Protocol: "valve", Port: 27015},
	{ID: "serioussam", Name: "Serious Sam", ReleaseYear: 2001, Protocol: "gamespy1", Port: 25600, PortQueryOffset: 1, Aliases: []string{"ss"}},
	{ID: "serioussam2", Name: "Serious Sam 2", ReleaseYear: 2005, Protocol: "gamespy2", Port: 25600, Aliases: []string{"ss2"}},
	{ID: "shatteredhorizon", Name: "Shattered Horizon", ReleaseYear: 2009, Protocol: "valve", Port: 27015},
	{ID: "sstse", Name: "Serious Sam: The Second Encounter", ReleaseYear: 2002, Protocol: "gamespy1", Port: 25600, PortQueryOffset: 1},
	{ID: "theship", Name: "The Ship", ReleaseYear: 2006, Protocol: "valve", Port: 27015, Aliases: []string{"ship"}},
	{ID: "shogo", Name: "Shogo", ReleaseYear: 1998, Protocol: "gamespy1", PortQuery: 27888},
	{ID: "sin", Name: "SiN", ReleaseYear: 1998, Protocol: "gamespy1", PortQuery: 22450},
	{ID: "sinepisodes", Name: "SiN Episodes", ReleaseYear: 2006, Protocol: "valve", Port: 27015, Aliases: []string{"sinep"}},
	{ID: "sof", Name: "Soldier of Fortune", ReleaseYear: 2000, Protocol: "gamespy1", Port: 28910, PortQueryOffset: 1},
	{ID: "sof2", Name: "Soldier of Fortune 2", ReleaseYear: 2002, Protocol: "quake3", PortQuery: 20100},
	{ID: "sotf", Name: "Sons Of The Forest", ReleaseYear: 2023, Protocol: "valve", Port: 8766, PortQuery: 27016, Aliases: []string{"sonsoftheforest"}},
	{ID: "soulmask", Name: "Soulmask", ReleaseYear: 2024, Protocol: "valve", Port: 8777, PortQuery: 27015},
	{ID: "stalker", Name: "S.T.A.L.K.E.R.", ReleaseYear: 2007, Protocol: "gamespy3", Port: 5445, PortQueryOffset: 2},
	{ID: "stn", Name: "Survive the Nights", ReleaseYear: 2017, Protocol: "valve", Port: 7950, PortQueryOffset: 1},
	{ID: "stbc", Name: "Star Trek: Bridge Commander", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 22101},
	{ID: "stvef", Name: "Star Trek: Voyager - Elite Force", ReleaseYear: 2000, Protocol: "quake3", PortQuery: 27960},
	{ID: "stvef2", Name: "Star Trek: Voyager - Elite Force 2", ReleaseYear: 2003, Protocol: "quake3", PortQuery: 29253},
	{ID: "swb", Name: "Star Wars: Battlefront", ReleaseYear: 2004, Protocol: "gamespy2", PortQuery: 3658, Aliases: []string{"swbf"}},
	{ID: "swb2", Name: "Star Wars: Battlefront 2", ReleaseYear: 2005, Protocol: "gamespy2", PortQuery: 3658, Aliases: []string{"swbf2"}},
	{ID: "swjkja", Name: "Star Wars Jedi Knight: Jedi Academy", ReleaseYear: 2003, Protocol: "quake3", PortQuery: 29070, Aliases: []string{"swjk"}},
	{ID: "swjk2jo", Name: "Star Wars Jedi Knight II: Jedi Outcast", ReleaseYear: 2002, Protocol: "quake3", PortQuery: 28070, Aliases: []string{"swjk2"}},
	{ID: "swrc", Name: "Star Wars: Republic Commando", ReleaseYear: 2005, Protocol: "gamespy2", Port: 7777, PortQuery: 11138},
	{ID: "starbound", Name: "Starbound", ReleaseYear: 2016, Protocol: "valve", Port: 21025},
	{ID: "suicidesurvival", Name: "Suicide Survival", ReleaseYear: 2008, Protocol: "valve", Port: 27015},
	{ID: "swat4", Name: "SWAT 4", ReleaseYear: 2005, Protocol: "gamespy2", Port: 10480, PortQueryOffset: 2},
	{ID: "svencoop", Name: "Sven Coop", ReleaseYear: 1999, Protocol: "valve", Port: 27015},
	{ID: "synergy", Name: "Synergy", ReleaseYear: 2005, Protocol: "valve", Port: 27015},
	{ID: "tacticalops", Name: "Tactical Ops", ReleaseYear: 1999, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1},
	{ID: "toh", Name: "Take On Helicopters", ReleaseYear: 2011, Protocol: "gamespy1", Port: 2302, PortQueryOffset: 1, Aliases: []string{"takeonhelicopters"}},
	{ID: "teamfactor", Name: "Team Factor", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 57778},
	{ID: "tfc", Name: "Team Fortress Classic", ReleaseYear: 1999, Protocol: "valve", Port: 27015},
	{ID: "teamfortress2", Name: "Team Fortress 2", ReleaseYear: 2007, Protocol: "valve", Port: 27015, Aliases: []string{"tf2"}},
	{ID: "teamspeak3", Name: "Teamspeak 3", ReleaseYear: 2011, Protocol: "teamspeak3", Port: 9987},
	{ID: "terminus", Name: "Terminus", ReleaseYear: 2000, Protocol: "gamespy1", PortQuery: 12286},
	{ID: "terrariatshock", Name: "Terraria - TShock", ReleaseYear: 2011, Protocol: "terraria", Port: 7777, PortQueryOffset: 101, Aliases: []string{"terraria"}},
	{ID: "tce", Name: "The Cenozoic Era", ReleaseYear: 2024, Protocol: "valve", Port: 7777, PortQueryOffset: 1},
	{ID: "theforest", Name: "The Forest", ReleaseYear: 2014, Protocol: "valve", Port: 27015, PortQueryOffset: 1, Aliases: []string{"forrest"}},
	{ID: "thefront", Name: "The Front", ReleaseYear: 2023, Protocol: "valve", PortQuery: 27015},
	{ID: "thps3", Name: "Tony Hawk's Pro Skater 3", ReleaseYear: 2001, Protocol: "gamespy1", PortQuery: 6500},
	{ID: "thps4", Name: "Tony Hawk's Pro Skater 4", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 6500},
	{ID: "thu2", Name: "Tony Hawk's Underground 2", ReleaseYear: 2004, Protocol: "gamespy1", PortQuery: 5153},
	{ID: "towerunite", Name: "Tower Unite", ReleaseYear: 2016, Protocol: "valve", Port: 27015},
	{ID: "tremulous", Name: "Tremulous", ReleaseYear: 2006, Protocol: "quake3", PortQuery: 30720},
	{ID: "tribesvengeance", Name: "Tribes: Vengeance", ReleaseYear: 2004, Protocol: "gamespy2", Port: 7777, PortQueryOffset: 1},
	{ID: "tron20", Name: "Tron 2.0", ReleaseYear: 2003, Protocol: "gamespy2", PortQuery: 27888},
	{ID: "thespecialists", Name: "The Specialists", ReleaseYear: 2002, Protocol: "valve", Port: 27015},
	{ID: "turok2", Name: "Turok 2", ReleaseYear: 1998, Protocol: "gamespy1", PortQuery: 12880},
	{ID: "u2tax", Name: "Unreal 2: The Awakening - XMP", ReleaseYear: 2003, Protocol: "unreal2", Port: 7777, PortQueryOffset: 1},
	{ID: "universalcombat", Name: "Universal Combat", ReleaseYear: 2004, Protocol: "ase", Port: 1135, PortQueryOffset: 123},
	{ID: "unreal", Name: "Unreal", ReleaseYear: 1998, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1},
	{ID: "unturned", Name: "unturned", ReleaseYear: 2014, Protocol: "valve", Port: 27015, PortQueryOffset: 1},
	{ID: "unrealtournament", Name: "Unreal Tournament", ReleaseYear: 1993, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1, Aliases: []string{"ut"}},
	{ID: "unrealtournament2003", Name: "Unreal Tournament 2003", ReleaseYear: 2003, Protocol: "unreal2", Port: 7757, PortQueryOffset: 1, Aliases: []string{"ut2003"}},
	{ID: "unrealtournament2004", Name: "Unreal Tournament 2004", ReleaseYear: 2004, Protocol: "unreal2", Port: 7777, PortQueryOffset: 1, Aliases: []string{"ut2004"}},
	{ID: "urbanterror", Name: "Urban Terror", ReleaseYear: 2000, Protocol: "quake3", PortQuery: 27960},
	{ID: "v8sc", Name: "V8 Supercar Challenge", ReleaseYear: 2002, Protocol: "gamespy1", PortQuery: 16700, Aliases: []string{"v8supercar"}},
	{ID: "valheim", Name: "Valheim", ReleaseYear: 2021, Protocol: "valve", Port: 2456, PortQueryOffset: 1},
	{ID: "vein", Name: "VEIN", ReleaseYear: 2024, Protocol: "valve", Port: 7777, PortQueryOffset: 1},
	{ID: "vcm", Name: "Vice City Multiplayer", ReleaseYear: 2015, Protocol: "vcmp", Port: 8192, Aliases: []string{"vcmp"}},
	{ID: "vietcong", Name: "Vietcong", ReleaseYear: 2003, Protocol: "gamespy1", Port: 5425, PortQuery: 15425},
	{ID: "vietcong2", Name: "Vietcong 2", ReleaseYear: 2005, Protocol: "gamespy2", Port: 5001, PortQuery: 19967},
	{ID: "vrising", Name: "V Rising", ReleaseYear: 2022, Protocol: "valve", Port: 27015},
	{ID: "vampireslayer", Name: "Vampire Slayer", ReleaseYear: 2000, Protocol: "valve", Port: 27015, Aliases: []string{"vs"}},
	{ID: "warsow", Name: "Warsow", ReleaseYear: 2012, Protocol: "warsow", Port: 44400},
	{ID: "warfork", Name: "Warfork", ReleaseYear: 2019, Protocol: "warsow", PortQuery: 44400},
	{ID: "wot", Name: "Wheel of Time", ReleaseYear: 1999, Protocol: "gamespy1", Port: 7777, PortQueryOffset: 1, Aliases: []string{"wheeloftime"}},
	{ID: "wolfenstein", Name: "Wolfenstein", ReleaseYear: 2009, Protocol: "doom3", Port: 27666, Aliases: []string{"wolfenstein2009"}},
	{ID: "wet", Name: "Wolfenstein: Enemy Territory", ReleaseYear: 2003, Protocol: "quake3", PortQuery: 27960, Aliases: []string{"wolfensteinet"}},
	{ID: "wurmunlimited", Name: "Wurm Unlimited", ReleaseYear: 2006, Protocol: "valve", Port: 3724, PortQuery: 27016, Aliases: []string{"wurm"}},
	{ID: "xonotic", Name: "Xonotic", ReleaseYear: 2011, Protocol: "xonotic", Port: 26000},
	{ID: "wop", Name: "World Of Padman", ReleaseYear: 2007, Protocol: "quake3", Port: 26000},
	{ID: "xpandrally", Name: "Xpand Rally", ReleaseYear: 2004, Protocol: "ase", Port: 28015, PortQueryOffset: 123},
	{ID: "zombiemaster", Name: "Zombie Master", ReleaseYear: 2007, Protocol: "valve", Port: 27015},
	{ID: "zps", Name: "Zombie Panic: Source", ReleaseYear: 2007, Protocol: "valve", Port: 27015},
}
