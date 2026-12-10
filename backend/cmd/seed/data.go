package main

type lookup struct{ slug, name string }

var platforms = []lookup{
	{"steam", "Steam"},
	{"gog", "GOG.com"},
	{"epic", "Epic Games"},
	{"ea-app", "EA App"},
	{"ubisoft-connect", "Ubisoft Connect"},
	{"battle-net", "Battle.net"},
	{"xbox", "Xbox"},
	{"playstation", "PlayStation"},
	{"nintendo", "Nintendo"},
}

// How the platform appears in an Eneba-style listing name.
var platformLabel = map[string]string{
	"steam":           "Steam Key",
	"gog":             "GOG.COM Key",
	"epic":            "Epic Games Key",
	"ea-app":          "EA App Key",
	"ubisoft-connect": "Ubisoft Connect Key",
	"battle-net":      "Battle.net Key",
	"xbox":            "Xbox Live Key",
	"playstation":     "PSN Key",
	"nintendo":        "Nintendo eShop Key",
}

var consolePlatforms = map[string]bool{"xbox": true, "playstation": true, "nintendo": true}

var regions = []lookup{
	{"global", "Global"},
	{"europe", "Europe"},
	{"north-america", "North America"},
	{"united-kingdom", "United Kingdom"},
}

var regionLabel = map[string]string{
	"global":         "GLOBAL",
	"europe":         "EUROPE",
	"north-america":  "NORTH AMERICA",
	"united-kingdom": "UNITED KINGDOM",
}

var genres = []lookup{
	{"action", "Action"},
	{"adventure", "Adventure"},
	{"rpg", "RPG"},
	{"shooter", "Shooter"},
	{"strategy", "Strategy"},
	{"simulation", "Simulation"},
	{"sports", "Sports"},
	{"racing", "Racing"},
	{"indie", "Indie"},
	{"horror", "Horror"},
	{"open-world", "Open World"},
	{"multiplayer", "Multiplayer"},
	{"puzzle", "Puzzle"},
	{"fighting", "Fighting"},
}

type seller struct {
	name   string
	rating float64
	sales  int
}

var sellers = []seller{
	{"PixelVault", 4.9, 184_320},
	{"KeyHarbor", 4.8, 96_410},
	{"GameNest", 4.7, 71_250},
	{"LootLane", 4.5, 38_900},
	{"CodeCrate", 4.3, 12_770},
	{"NovaKeys", 4.1, 4_310},
}

type title struct {
	name      string
	released  string // YYYY-MM-DD
	msrpCents int
	genres    []string
	platforms []string // in order of preference for listings
	blurb     string
}

var games = []title{
	{"The Witcher 3: Wild Hunt", "2015-05-19", 2999, []string{"rpg", "open-world", "adventure"}, []string{"gog", "steam", "xbox", "playstation", "nintendo"}, "Hunt monsters for coin as Geralt of Rivia in a vast, war-torn open world."},
	{"Cyberpunk 2077", "2020-12-10", 5999, []string{"rpg", "open-world", "shooter"}, []string{"gog", "steam", "epic", "xbox", "playstation"}, "An open-world action RPG set in the megalopolis of Night City."},
	{"Elden Ring", "2022-02-25", 5999, []string{"rpg", "action", "open-world"}, []string{"steam", "xbox", "playstation"}, "Rise, Tarnished, and explore the Lands Between in this sprawling action RPG."},
	{"Red Dead Redemption 2", "2019-11-05", 5999, []string{"action", "open-world", "adventure"}, []string{"steam", "epic", "xbox", "playstation"}, "An epic tale of outlaw life in America's unforgiving heartland."},
	{"Grand Theft Auto V", "2015-04-14", 2999, []string{"action", "open-world", "multiplayer"}, []string{"steam", "epic", "xbox", "playstation"}, "Three criminals, one city, and a series of daring heists across Los Santos."},
	{"Baldur's Gate 3", "2023-08-03", 5999, []string{"rpg", "strategy"}, []string{"steam", "gog", "playstation", "xbox"}, "Gather your party and return to the Forgotten Realms in a story of fellowship and betrayal."},
	{"Hogwarts Legacy", "2023-02-10", 5999, []string{"rpg", "open-world", "adventure"}, []string{"steam", "epic", "xbox", "playstation", "nintendo"}, "Live the unwritten as a student at Hogwarts in the 1800s."},
	{"Stardew Valley", "2016-02-26", 1399, []string{"simulation", "indie"}, []string{"steam", "gog", "nintendo", "xbox"}, "Inherit your grandfather's old farm plot and build a new life in Pelican Town."},
	{"Hollow Knight", "2017-02-24", 1499, []string{"action", "indie", "adventure"}, []string{"steam", "gog", "nintendo", "xbox"}, "Explore a vast, ruined kingdom of insects and heroes."},
	{"Hollow Knight: Silksong", "2025-09-04", 1999, []string{"action", "indie", "adventure"}, []string{"steam", "gog", "nintendo", "xbox", "playstation"}, "Play as Hornet and ascend a haunted kingdom ruled by silk and song."},
	{"Hades", "2020-09-17", 2499, []string{"action", "indie"}, []string{"steam", "epic", "nintendo"}, "Defy the god of the dead as you hack and slash out of the Underworld."},
	{"Hades II", "2025-09-25", 2999, []string{"action", "indie"}, []string{"steam", "epic", "nintendo"}, "Battle beyond the Underworld as the immortal Princess of the Underworld."},
	{"Minecraft: Java & Bedrock Edition", "2011-11-18", 2995, []string{"simulation", "adventure", "multiplayer"}, []string{"xbox", "nintendo", "playstation"}, "Build, explore and survive in an infinite world of blocks."},
	{"Terraria", "2011-05-16", 999, []string{"indie", "adventure", "multiplayer"}, []string{"steam", "gog", "nintendo"}, "Dig, fight, explore and build in a world that is yours to shape."},
	{"Sekiro: Shadows Die Twice", "2019-03-22", 5999, []string{"action", "adventure"}, []string{"steam", "xbox", "playstation"}, "Carve your own path to vengeance as a one-armed shinobi."},
	{"Dark Souls III", "2016-04-12", 5999, []string{"rpg", "action"}, []string{"steam", "xbox", "playstation"}, "As fires fade and the world falls into ruin, journey into a universe of colossal enemies."},
	{"Monster Hunter Wilds", "2025-02-28", 6999, []string{"action", "rpg", "multiplayer"}, []string{"steam", "xbox", "playstation"}, "Hunt colossal monsters across untamed, ever-changing lands."},
	{"Resident Evil 4", "2023-03-24", 3999, []string{"horror", "action"}, []string{"steam", "xbox", "playstation"}, "Leon S. Kennedy's mission to rescue the president's daughter, reimagined."},
	{"Resident Evil Village", "2021-05-07", 3999, []string{"horror", "action"}, []string{"steam", "xbox", "playstation"}, "Survival horror like never before in a mysterious European village."},
	{"Dead Space", "2023-01-27", 5999, []string{"horror", "shooter"}, []string{"steam", "ea-app", "xbox", "playstation"}, "The sci-fi survival horror classic, rebuilt from the ground up."},
	{"Alan Wake 2", "2023-10-27", 4999, []string{"horror", "adventure"}, []string{"epic", "xbox", "playstation"}, "A string of ritualistic murders threatens a small town in the Pacific Northwest."},
	{"DOOM Eternal", "2020-03-20", 3999, []string{"shooter", "action"}, []string{"steam", "xbox", "playstation"}, "Hell's armies have invaded Earth. Rip and tear across dimensions."},
	{"DOOM: The Dark Ages", "2025-05-15", 6999, []string{"shooter", "action"}, []string{"steam", "xbox", "playstation"}, "The medieval prequel: become the Slayer in a war against Hell."},
	{"Call of Duty: Black Ops 6", "2024-10-25", 6999, []string{"shooter", "multiplayer"}, []string{"battle-net", "steam", "xbox", "playstation"}, "A spy thriller set in the early 90s, plus Multiplayer and Zombies."},
	{"Battlefield 6", "2025-10-10", 6999, []string{"shooter", "multiplayer"}, []string{"steam", "ea-app", "xbox", "playstation"}, "All-out warfare with fully destructible environments."},
	{"Diablo IV", "2023-06-06", 6999, []string{"rpg", "action", "multiplayer"}, []string{"battle-net", "steam", "xbox", "playstation"}, "Battle the forces of Hell across the dark open world of Sanctuary."},
	{"Sid Meier's Civilization VII", "2025-02-11", 6999, []string{"strategy"}, []string{"steam", "epic", "xbox", "playstation", "nintendo"}, "Build an empire to stand the test of time."},
	{"Total War: Warhammer III", "2022-02-17", 5999, []string{"strategy"}, []string{"steam", "epic"}, "The cataclysmic conclusion to the Total War: Warhammer trilogy."},
	{"Age of Empires IV", "2021-10-28", 3999, []string{"strategy"}, []string{"steam", "xbox"}, "Lead empires through pivotal moments of history in real-time strategy."},
	{"Cities: Skylines II", "2023-10-24", 4999, []string{"simulation", "strategy"}, []string{"steam", "xbox"}, "Raise a city from the ground up and transform it into a thriving metropolis."},
	{"Microsoft Flight Simulator 2024", "2024-11-19", 6999, []string{"simulation"}, []string{"steam", "xbox"}, "Pursue aviation careers in a living, detailed recreation of the planet."},
	{"Euro Truck Simulator 2", "2012-10-19", 1999, []string{"simulation", "racing"}, []string{"steam"}, "Travel across Europe as king of the road, delivering cargo."},
	{"Forza Horizon 5", "2021-11-09", 5999, []string{"racing", "open-world"}, []string{"steam", "xbox"}, "Explore the vibrant open-world landscapes of Mexico with hundreds of cars."},
	{"EA Sports FC 26", "2025-09-26", 6999, []string{"sports", "multiplayer"}, []string{"ea-app", "steam", "xbox", "playstation", "nintendo"}, "The world's game, with more than 20,000 players and 700 teams."},
	{"NBA 2K26", "2025-09-05", 6999, []string{"sports"}, []string{"steam", "xbox", "playstation", "nintendo"}, "Rise to the occasion in the latest basketball simulation."},
	{"F1 25", "2025-05-30", 6999, []string{"racing", "sports"}, []string{"steam", "ea-app", "xbox", "playstation"}, "The official game of the 2025 FIA Formula One World Championship."},
	{"Assassin's Creed Shadows", "2025-03-20", 6999, []string{"action", "open-world", "adventure"}, []string{"ubisoft-connect", "steam", "xbox", "playstation"}, "Live the intertwined stories of a shinobi and a samurai in feudal Japan."},
	{"Far Cry 6", "2021-10-07", 5999, []string{"shooter", "open-world"}, []string{"ubisoft-connect", "epic", "xbox", "playstation"}, "Join a modern-day guerrilla revolution on a tropical island."},
	{"Tom Clancy's Rainbow Six Siege", "2015-12-01", 1999, []string{"shooter", "multiplayer"}, []string{"ubisoft-connect", "steam", "xbox", "playstation"}, "Master the art of destruction in intense 5v5 tactical combat."},
	{"It Takes Two", "2021-03-26", 3999, []string{"adventure", "puzzle", "multiplayer"}, []string{"ea-app", "steam", "xbox", "playstation", "nintendo"}, "A genre-bending co-op adventure built purely for two."},
	{"Portal 2", "2011-04-19", 999, []string{"puzzle", "adventure"}, []string{"steam"}, "Think with portals in the sequel to the acclaimed puzzle game."},
	{"Celeste", "2018-01-25", 1999, []string{"indie", "puzzle"}, []string{"steam", "epic", "nintendo", "xbox"}, "Help Madeline survive her inner demons on her journey up Celeste Mountain."},
	{"Disco Elysium - The Final Cut", "2021-03-30", 3999, []string{"rpg", "indie"}, []string{"steam", "gog", "xbox", "playstation", "nintendo"}, "A detective RPG where you solve a murder, or become a hero, or a disaster."},
	{"Mortal Kombat 1", "2023-09-19", 6999, []string{"fighting"}, []string{"steam", "xbox", "playstation", "nintendo"}, "Discover a reborn Mortal Kombat Universe created by Fire God Liu Kang."},
	{"Tekken 8", "2024-01-26", 6999, []string{"fighting"}, []string{"steam", "xbox", "playstation"}, "Fist meets fate in the next chapter of the legendary fighting series."},
	{"Street Fighter 6", "2023-06-02", 5999, []string{"fighting"}, []string{"steam", "xbox", "playstation"}, "Capcom's latest Street Fighter, with World Tour, Fighting Ground and Battle Hub."},
	{"Helldivers 2", "2024-02-08", 3999, []string{"shooter", "multiplayer"}, []string{"steam", "playstation"}, "Join the Helldivers and spread managed democracy across the galaxy."},
	{"Palworld", "2024-01-19", 2999, []string{"adventure", "multiplayer", "indie"}, []string{"steam", "xbox"}, "Befriend and collect mysterious creatures called Pals in a vast world."},
	{"Lethal Company", "2023-10-23", 999, []string{"horror", "indie", "multiplayer"}, []string{"steam"}, "A co-op horror about scavenging abandoned moons to sell scrap to the Company."},
	{"Black Myth: Wukong", "2024-08-20", 5999, []string{"action", "rpg"}, []string{"steam", "epic", "playstation"}, "An action RPG rooted in Chinese mythology, following the Destined One."},
	{"Starfield", "2023-09-06", 6999, []string{"rpg", "open-world"}, []string{"steam", "xbox"}, "Bethesda's first new universe in 25 years: explore the stars."},
	{"Fallout 4", "2015-11-10", 1999, []string{"rpg", "open-world", "shooter"}, []string{"steam", "gog", "xbox", "playstation"}, "As the sole survivor of Vault 111, rebuild in the post-nuclear wasteland."},
	{"The Elder Scrolls V: Skyrim Special Edition", "2016-10-28", 3999, []string{"rpg", "open-world"}, []string{"steam", "gog", "xbox", "playstation", "nintendo"}, "The legendary open-world RPG, remastered with stunning detail."},
	{"Mass Effect Legendary Edition", "2021-05-14", 5999, []string{"rpg", "shooter"}, []string{"ea-app", "steam", "xbox", "playstation"}, "Relive the legend of Commander Shepard across the full trilogy."},
	{"Death Stranding Director's Cut", "2022-03-30", 3999, []string{"action", "adventure"}, []string{"steam", "epic", "playstation"}, "Reconnect a fractured society in Hideo Kojima's genre-defying journey."},
	{"God of War", "2022-01-14", 4999, []string{"action", "adventure"}, []string{"steam", "playstation"}, "Kratos and his son Atreus journey through the realms of Norse myth."},
	{"Marvel's Spider-Man 2", "2025-01-30", 5999, []string{"action", "open-world"}, []string{"steam", "epic", "playstation"}, "Peter Parker and Miles Morales face the ultimate test of strength."},
	{"Kingdom Come: Deliverance II", "2025-02-04", 5999, []string{"rpg", "open-world"}, []string{"steam", "gog", "epic", "xbox", "playstation"}, "A thrilling story-driven open-world RPG set in 15th-century Bohemia."},
	{"Clair Obscur: Expedition 33", "2025-04-24", 4999, []string{"rpg"}, []string{"steam", "epic", "xbox", "playstation"}, "Lead Expedition 33 to destroy the Paintress in a Belle Époque-inspired RPG."},
}

var dlcs = []title{
	{"Cyberpunk 2077: Phantom Liberty", "2023-09-26", 2999, []string{"rpg", "shooter"}, []string{"gog", "steam", "xbox", "playstation"}, "A spy-thriller expansion for Cyberpunk 2077 set in Dogtown."},
	{"Elden Ring: Shadow of the Erdtree", "2024-06-21", 3999, []string{"rpg", "action"}, []string{"steam", "xbox", "playstation"}, "Journey into the Land of Shadow in Elden Ring's expansion."},
	{"The Witcher 3: Wild Hunt - Blood and Wine", "2016-05-31", 1999, []string{"rpg", "open-world"}, []string{"gog", "steam"}, "Travel to Toussaint, a land untouched by war, in Geralt's final adventure."},
	{"Hogwarts Legacy: Dark Arts Pack", "2023-02-10", 1499, []string{"rpg"}, []string{"steam", "epic"}, "A Thestral mount, Dark Arts cosmetics and the Dark Arts Battle Arena."},
	{"Forza Horizon 5: Rally Adventure", "2023-03-29", 1999, []string{"racing"}, []string{"steam", "xbox"}, "Race through the wild Sierra Nueva with new rally cars and events."},
	{"Diablo IV: Vessel of Hatred", "2024-10-08", 3999, []string{"rpg", "action"}, []string{"battle-net", "steam", "xbox", "playstation"}, "Venture into the jungles of Nahantu with the new Spiritborn class."},
}

type cardSpec struct {
	name      string
	platform  string
	region    string
	faceCents int
	kind      string // gift_card or subscription
	blurb     string
}

var cards = []cardSpec{
	{"Steam Gift Card 10 EUR", "steam", "europe", 1000, "gift_card", "Add 10 EUR to your Steam Wallet."},
	{"Steam Gift Card 20 EUR", "steam", "europe", 2000, "gift_card", "Add 20 EUR to your Steam Wallet."},
	{"Steam Gift Card 50 EUR", "steam", "europe", 5000, "gift_card", "Add 50 EUR to your Steam Wallet."},
	{"PlayStation Store Gift Card 10 EUR", "playstation", "europe", 1000, "gift_card", "Top up your PlayStation Store wallet with 10 EUR."},
	{"PlayStation Store Gift Card 25 EUR", "playstation", "europe", 2500, "gift_card", "Top up your PlayStation Store wallet with 25 EUR."},
	{"PlayStation Store Gift Card 50 EUR", "playstation", "europe", 5000, "gift_card", "Top up your PlayStation Store wallet with 50 EUR."},
	{"Xbox Gift Card 15 EUR", "xbox", "europe", 1500, "gift_card", "Add 15 EUR to your Microsoft account for games, apps and more."},
	{"Xbox Gift Card 25 EUR", "xbox", "europe", 2500, "gift_card", "Add 25 EUR to your Microsoft account for games, apps and more."},
	{"Nintendo eShop Card 15 EUR", "nintendo", "europe", 1500, "gift_card", "Add 15 EUR to your Nintendo eShop balance."},
	{"Nintendo eShop Card 25 EUR", "nintendo", "europe", 2500, "gift_card", "Add 25 EUR to your Nintendo eShop balance."},
	{"Battle.net Gift Card 20 EUR", "battle-net", "europe", 2000, "gift_card", "Add 20 EUR to your Battle.net balance."},
	{"EA App Gift Card 25 EUR", "ea-app", "global", 2500, "gift_card", "Add 25 EUR of credit to your EA account."},
	{"Xbox Game Pass Ultimate 1 Month", "xbox", "europe", 1799, "subscription", "Hundreds of high-quality games on console, PC and cloud for one month."},
	{"Xbox Game Pass Ultimate 3 Months", "xbox", "europe", 5397, "subscription", "Hundreds of high-quality games on console, PC and cloud for three months."},
	{"PlayStation Plus Essential 3 Months", "playstation", "europe", 2599, "subscription", "Online multiplayer, monthly games and exclusive discounts for three months."},
	{"PlayStation Plus Extra 12 Months", "playstation", "europe", 12599, "subscription", "A catalog of hundreds of PS5 and PS4 games for twelve months."},
}

type bannerSpec struct {
	title, subtitle, link string
}

var banners = []bannerSpec{
	{"Winter Sale is live", "Up to 75% off thousands of game keys", "/store?sort=discount"},
	{"New releases", "The latest games, delivered instantly", "/store?sort=newest"},
	{"Gift cards", "Top up Steam, PlayStation, Xbox and more", "/store?type=gift_card"},
}

type blockSpec struct {
	typ, title, config string
}

var homepageBlocks = []blockSpec{
	{"banner", "Featured", `{}`},
	{"deals", "Top deals", `{"limit": 12}`},
	{"best-sellers", "Best sellers", `{"limit": 12}`},
	{"new-releases", "New releases", `{"limit": 12}`},
}

// Cover art for games and DLC, keyed by title name (every platform and region
// listing of a title shares one cover). The images belong to their publishers;
// we only link to the stores' public image CDNs (Steam, and the Microsoft Store
// for the two titles not on Steam) and never host or store the files. Each URL
// was checked to return a 600x900-ish JPEG. Gift cards and subscriptions have
// no entry and fall back to the generated cover in the frontend.
var coverURLs = map[string]string{
	"The Witcher 3: Wild Hunt":        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/292030/dd1c19c4e41b120ddfa35734cc31f79254c25082/library_capsule.jpg",
	"Cyberpunk 2077":                  "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1091500/6399de67cce3cecadce7900e03f6e09ff910a235/library_capsule.jpg",
	"Elden Ring":                      "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1245620/library_600x900.jpg",
	"Red Dead Redemption 2":           "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1174180/library_600x900.jpg",
	"Grand Theft Auto V":              "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/271590/library_600x900.jpg",
	"Baldur's Gate 3":                 "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1086940/library_600x900.jpg",
	"Hogwarts Legacy":                 "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/990080/dca9bb926befe37ff9754e3336cd9fe4c969c1e9/library_capsule.jpg",
	"Stardew Valley":                  "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/413150/library_600x900.jpg",
	"Hollow Knight":                   "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/367520/1eebc7e077ee345f126df35cd99c124273c4e4e3/library_capsule.jpg",
	"Hollow Knight: Silksong":         "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1030300/93637c34351160eaa7d7ff0cce69cb4312abb819/library_capsule.jpg",
	"Hades":                           "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1145360/library_600x900.jpg",
	"Hades II":                        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1145350/2ba105370a00877459144db0dd68af5f2d338429/library_capsule.jpg",
	"Terraria":                        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/105600/library_600x900.jpg",
	"Sekiro: Shadows Die Twice":       "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/814380/library_600x900.jpg",
	"Dark Souls III":                  "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/374320/library_600x900.jpg",
	"Monster Hunter Wilds":            "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2246340/e3fc16c6bc498891e952500eda05fe6462ceb9f0/library_600x900.jpg",
	"Resident Evil 4":                 "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2050650/library_600x900.jpg",
	"Resident Evil Village":           "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1196590/library_600x900.jpg",
	"Dead Space":                      "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1693980/library_600x900.jpg",
	"DOOM Eternal":                    "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/782330/library_600x900.jpg",
	"DOOM: The Dark Ages":             "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3017860/e670b2a17acb4bfd60dfb8fb6d4d8cb5b1d5c07c/library_600x900.jpg",
	"Call of Duty: Black Ops 6":       "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2933620/hero_capsule.jpg",
	"Battlefield 6":                   "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2807960/5efba891507f611d94ef6685cc2af7cd0640f55d/library_capsule.jpg",
	"Diablo IV":                       "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2344520/94a971a57dbfc1a8d9ddcb3ec39cfd93e2418d23/library_capsule.jpg",
	"Sid Meier's Civilization VII":    "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1295660/library_600x900.jpg",
	"Total War: Warhammer III":        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1142710/library_600x900.jpg",
	"Age of Empires IV":               "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1466860/library_600x900.jpg",
	"Cities: Skylines II":             "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/949230/library_600x900.jpg",
	"Microsoft Flight Simulator 2024": "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2537590/360b0a83bcf30de3cfc5c59efa280e3b998b41a8/library_600x900.jpg",
	"Euro Truck Simulator 2":          "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/227300/library_600x900.jpg",
	"Forza Horizon 5":                 "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1551360/library_600x900.jpg",
	"EA Sports FC 26":                 "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3405690/3e62e7456809a5cf182104711ed7465762d3b5fb/library_capsule.jpg",
	"NBA 2K26":                        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3472040/bebd889b3d90330de84453f42c4dfd525a9ea06f/library_600x900.jpg",
	"F1 25":                           "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3059520/660d69e1717e93fcabc23f85100d123892ace85c/library_capsule.jpg",
	"Assassin's Creed Shadows":        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3159330/bdab6ed673aea5877d76e8c99c696ced92cf0d12/library_capsule.jpg",
	"Far Cry 6":                       "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2369390/library_600x900.jpg",
	"Tom Clancy's Rainbow Six Siege":  "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/359550/5878a9291aaf2334e08424c6db8e9635d9fa05b4/library_capsule.jpg",
	"It Takes Two":                    "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1426210/library_600x900.jpg",
	"Portal 2":                        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/620/library_600x900.jpg",
	"Celeste":                         "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/504230/library_600x900.jpg",
	"Disco Elysium - The Final Cut":   "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/632470/library_600x900.jpg",
	"Mortal Kombat 1":                 "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1971870/library_600x900.jpg",
	"Tekken 8":                        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1778820/library_600x900.jpg",
	"Street Fighter 6":                "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1364780/68211efdd07a0e530070fe5a620cc8cab54cb17b/library_600x900.jpg",
	"Helldivers 2":                    "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/553850/8e19ddf4d639bfdd03f258279a74fd53d4d90adb/library_capsule.jpg",
	"Palworld":                        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1623730/f85c38b444047c686d44eea5f649c9ae761fd06a/library_capsule.jpg",
	"Lethal Company":                  "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1966720/library_600x900.jpg",
	"Black Myth: Wukong":              "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2358720/library_600x900.jpg",
	"Starfield":                       "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1716740/library_600x900.jpg",
	"Fallout 4":                       "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/377160/library_600x900.jpg",
	"The Elder Scrolls V: Skyrim Special Edition": "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/489830/library_600x900.jpg",
	"Mass Effect Legendary Edition":               "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1328670/library_600x900.jpg",
	"Death Stranding Director's Cut":              "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1850570/library_600x900.jpg",
	"God of War":                                  "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1593500/library_600x900.jpg",
	"Marvel's Spider-Man 2":                       "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2651280/6fa28738ef8cde05390d3f0a9b942185b5763cbd/library_600x900.jpg",
	"Kingdom Come: Deliverance II":                "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1771300/library_600x900.jpg",
	"Clair Obscur: Expedition 33":                 "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1903340/8b21381a43ac5a535a838f723815f8fe14ceaf7c/library_600x900.jpg",
	// Not on Steam: Microsoft Store posters, resized by the CDN (?w=600).
	"Minecraft: Java & Bedrock Edition":         "https://store-images.s-microsoft.com/image/apps.808.14492077886571533.be42f4bd-887b-4430-8ed0-622341b4d2b0.c8274c53-105e-478b-9f4b-41b8088210a3?w=600",
	"Alan Wake 2":                               "https://store-images.s-microsoft.com/image/apps.53207.14335040691238971.69596c0b-00e0-49eb-a6ce-2535ef602b5e.610aeb08-6b0a-45d5-86cc-107b90e66c80?w=600",
	"Cyberpunk 2077: Phantom Liberty":           "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2138330/2e5045a9745983a73f7443dd441e6cdf0560d758/hero_capsule.jpg",
	"Elden Ring: Shadow of the Erdtree":         "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2778580/hero_capsule.jpg",
	"The Witcher 3: Wild Hunt - Blood and Wine": "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/378648/4388b2db7fc0bc39035a371cb5ae74e8b901ce31/hero_capsule.jpg",
	"Hogwarts Legacy: Dark Arts Pack":           "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1880832/hero_capsule.jpg",
	"Forza Horizon 5: Rally Adventure":          "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1613281/hero_capsule.jpg",
	"Diablo IV: Vessel of Hatred":               "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3043530/hero_capsule.jpg",
}
