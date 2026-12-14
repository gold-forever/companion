package addondata

// The data file is the contract with the addon. In each flavour folder the companion writes
// Interface/AddOns/GoldForever_Data/ with two files: GoldForever_Data.toc, which loads Data.lua, and
// Data.lua, which sets one global and nothing else:
//
//	GoldForever_Prices = {
//	  v = 1,                      -- integer: formatVersion
//	  at = <int>,                 -- epoch seconds: when the server built the prices
//	  shared = {                  -- optional: the account's shared lists and sale profiles
//	    at = <int>,               -- epoch seconds: when the set last changed
//	    lists = { { id = <string>, edited = <int>, string = <string> }, ... },
//	    profiles = { { id = <string>, edited = <int>, string = <string> }, ... },
//	  },
//	  characters = {              -- optional: the account's characters in this file's game
//	    { realm = <string>, name = <string> }, ...
//	  },
//	  namesWanted = {             -- optional: the IDs whose names in this client's locale the server lacks
//	    locale = <string>,        -- the client's GetLocale(), read from the flavour's newest save
//	    items = {<int>,...}, recipes = {...}, quests = {...}, factions = {...}, maps = {...},
//	  },
//	  candles = {                 -- optional: the day candles of the account's items in this game's markets
//	    [<market key>] = {
//	      [<item id>] = { from=<int>,d={ {open,high,low,close,listed}|false, ... } },
//	    },
//	  },
//	  markets = {
//	    [<market key>] = {
//	      [<item id>] = { value, minBuyout, players, scannedAt [, week] [, units = <int>] [,sold=<int>][,listed=<int>]
//	                    [,volatile=true][,dayPrice=<int>] },
//	    },
//	  },
//	}
//
// An item's numbers are integers: week is optional, and units, keyed so that it never takes week's
// place, is there only for a thin price. sold (units gone per 7 days) and listed (units in the market's
// latest scan) are keyed the same way and written only when the server sent them: 0 is a known none,
// and sold is left out under a day of scans. volatile, the site's Highly volatile tag, is written only
// when true, and dayPrice, the copper of today's hourly votes, only when the server sent one. Those four
// carry no spaces, to save 3 bytes a field.
//
// namesWanted lists, per kind, at most 2,000 IDs, those to ask first first (gf#397); a kind with none is
// {}. Each flavour's file carries the list of its own client's locale, and none when its saves name no
// locale or the server lists none for it.
//
// A plan's route and steps keep the server's field names (gf docs/api/companion.openapi.yaml,
// CompanionRoutePlan), copper as integers, items, recipes and NPCs by ID; an optional number is left out
// when absent and a flag written only when true:
//
//	<route> = { to=,cost=,back=,crafts=,training=[,unpricedSteps=][,gaps={{from=,to=},...}]
//	            [,ranks={{rank=<string>,at=[,cost=][,level=]},...}]
//	            [,recipesToBuy={{recipeId=,at=,itemId=,price=[,vendor=true]},...}]
//	            [,trainers={{npcId=[,map=][,x=<decimal>][,y=<decimal>]},...}], steps={ <step>, ... } }
//	<step>  = { from=,to=,recipeId=[,itemId=],crafts=,buyCrafts=,reagents={{itemId=,count=},...}[,cost=],
//	            back=,sold="week"|"part"|"none"[,perWeek=][,learn=true][,trainingCost=]
//	            [,buy=<purchase>][,tool=true][,buyTools={<purchase>,...}]
//	            [,madeWith={{itemId=,count=,recipeId=,skillLine=[,learn=true][,on=<string>]},...}] }
//	<purchase> = { itemId=,price=[,vendor=true] }
//
// A step's madeWith is the reagents made with another profession: count whole units for the step's
// buyCrafts, made by that profession's (skillLine) recipe recipeId, a spell ID, with learn when whoever
// makes it must first learn it from a trainer. on names the alt on the same realm that makes it; without
// on the character makes it itself. madeWith is left out when the server sent none, on when it sent
// none, and an addon from before either ignores it.
//
// A Forever realm is "". computedAt and scannedAt are epoch seconds; a trainer's x and y, percent of
// the map, are the only numbers that are not integers. Plans that would take the file over its limit
// are left out of it, with a warning.
//
// An item's candles (gf#444) are one entry a day from from, the first day's 00:00 UTC in epoch seconds,
// oldest first: false for a day without a candle, else copper then units. Candles that would take the
// file over its limit lose their least relevant items, the last of the fullest market first, with a
// warning.
//
// Past 65,536 literals the main chunk's table stops, and the rest of the entries of markets, candles and
// plans are assigned in functions of their own after it (chunks.go): Lua 5.1 refuses a function of over
// 262,143 constants. The table loaded is the same, so v does not change.
//
// A realm or name outside ASCII is written byte by byte as \ddd escapes, which Lua reads back as the
// same UTF-8. Keys and strings are quoted printable ASCII; every number but a trainer's x and y is an
// integer Lua holds exactly.

// formatVersion is Data.lua's v. It changes when an addon reading the file as it is would misread it:
// a field removed, renamed or given another type, or the item figures reordered. A new optional field
// does not, nor does dropping one an addon reads as absent: shared, characters, namesWanted, week,
// units, sold, listed, volatile, dayPrice, plans and candles were each added at v = 1, and dings was dropped at it.
const formatVersion = 1

// The addon's folder, which only the companion writes, and its files.
const (
	AddonName = "GoldForever_Data"
	tocFile   = AddonName + ".toc"
	dataFile  = "Data.lua"
)

// dataGlobal is the one global Data.lua sets.
const dataGlobal = "GoldForever_Prices"

// The fields of Data.lua's tables, as the addon reads them.
const (
	fieldVersion    = "v"
	fieldAt         = "at"
	fieldShared     = "shared"
	fieldLists      = "lists"
	fieldProfiles   = "profiles"
	fieldID         = "id"
	fieldEdited     = "edited"
	fieldString     = "string"
	fieldCharacters = "characters"
	fieldRealm      = "realm"
	fieldName       = "name"
	fieldMarkets    = "markets"
	fieldUnits      = "units"
	fieldSold       = "sold"
	fieldListed     = "listed"
	fieldVolatile   = "volatile"
	fieldDayPrice   = "dayPrice"
	// The names wanted table and its fields.
	fieldNamesWanted = "namesWanted"
	fieldLocale      = "locale"
	fieldItems       = "items"
	fieldRecipes     = "recipes"
	fieldQuests      = "quests"
	fieldFactions    = "factions"
	fieldMaps        = "maps"
	// The plans table's fields; a route's, a step's and their lists' are written in plans.go as the
	// server names them.
	fieldPlans       = "plans"
	fieldMarket      = "market"
	fieldProfessions = "professions"
	// The candles table and an item's fields in it.
	fieldCandles = "candles"
	fieldFrom    = "from"
	fieldDays    = "d"
)
