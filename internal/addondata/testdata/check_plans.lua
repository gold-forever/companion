-- Loads a Data.lua the companion wrote with the account's plans, with nothing else in reach, and checks
-- the table the addon's Path tab reads. Run: luajit check_plans.lua <Data.lua>
local env = {}
local chunk = assert(loadfile(arg[1]))
setfenv(chunk, env)
chunk()
local p = assert(env.GoldForever_Prices, "GoldForever_Prices is set")
assert(p.v == 1, "v stays 1")
local plans = assert(p.plans, "the plans table")
local g = assert(plans[""] and plans[""]["Goldsmith"], "a Forever character on realm \"\" by name")
assert(g.market == "forever-EU-normal-horde", "its market")
local tailoring = assert(g.professions[197] == nil and g.professions[171], "keyed by skill line")
assert(tailoring.skill == 150 and tailoring.computedAt == 1796811300 and tailoring.scannedAt == 1796806800, "skill and times")
local a = tailoring.auction
assert(a.to == 300 and a.cost == 494112 and a.back == 588230 and a.crafts == 230 and a.training == 50000, "the auction route's totals")
assert(#a.steps == 2, "both auction steps")
local s1 = a.steps[1]
assert(s1.from == 150 and s1.to == 164 and s1.recipeId == 7837 and s1.itemId == 6371, "step 1")
assert(s1.crafts == 23 and s1.buyCrafts == 27 and s1.cost == 2341 and s1.back == 3446, "step 1's numbers")
assert(#s1.reagents == 2 and s1.reagents[2].itemId == 6359 and s1.reagents[2].count == 2, "step 1's reagents")
assert(s1.sold == "none" and s1.learn == true and s1.trainingCost == 900 and s1.buy == nil, "step 1's flags")
local s2 = a.steps[2]
assert(s2.sold == "week" and s2.perWeek == 2744 and s2.learn == nil, "step 2")
assert(s2.buy.itemId == 5642 and s2.buy.price == 1800 and s2.buy.vendor == true, "step 2 buys its recipe")
assert(a.ranks[1].rank == "Artisan" and a.ranks[1].at == 225 and a.ranks[1].cost == 50000 and a.ranks[1].level == 35, "a rank")
assert(a.recipesToBuy[1].recipeId == 6624 and a.recipesToBuy[1].vendor == true, "a recipe to buy")
assert(a.trainers[1].npcId == 3347 and a.trainers[1].map == 1454 and a.trainers[1].x == 55.6 and a.trainers[1].y == 36.8, "a trainer")
assert(a.gaps == nil and a.unpricedSteps == nil, "no gaps, every step priced")
assert(#tailoring.vendor.steps == 1 and tailoring.vendor.steps[1].to == 300, "the vendor route")
local e = assert(plans['Zul\'jin "EU"']["\195\134rendil"], "a realm with quotes, a name outside ASCII")
local ea = e.professions[333].auction
local m1 = ea.steps[1].madeWith
assert(#m1 == 2, "step 1's materials made with another profession")
assert(m1[1].itemId == 2840 and m1[1].count == 356 and m1[1].recipeId == 2657 and m1[1].skillLine == 186 and m1[1].learn == true, "one to learn first")
assert(m1[2].itemId == 2841 and m1[2].count == 12 and m1[2].recipeId == 2659 and m1[2].skillLine == 186 and m1[2].learn == nil and m1[2].on == "Alt", "one known, made on an alt")
assert(m1[1].on == nil, "one the character makes itself")
assert(#ea.steps[2].madeWith == 1 and ea.steps[2].madeWith[1].itemId == 3576 and ea.steps[2].madeWith[1].learn == nil, "step 2's, known")
assert(s1.madeWith == nil and s2.madeWith == nil and e.professions[333].vendor.steps[1].madeWith == nil, "none where the server sent none")
local v = e.professions[333].vendor
assert(e.professions[333].scannedAt == nil, "no scan named")
assert(v.to == 280 and v.unpricedSteps == 2 and v.gaps[1].from == 280 and v.gaps[1].to == 300, "a gap")
local enchant = v.steps[1]
assert(enchant.itemId == nil and enchant.cost == nil and enchant.tool == true, "an enchant without a price, a tool")
assert(enchant.buyTools[1].itemId == 6219 and enchant.buyTools[1].price == 144 and enchant.buyTools[1].vendor == true, "a tool bought")
for realm in pairs(plans) do assert(realm ~= "Argent Dawn", "no retail character") end
print("ok")
