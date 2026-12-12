-- Loads a Data.lua the companion wrote with the account's candles, with nothing else in reach, and
-- checks the table the addon's auction house reads. Run: luajit check_candles.lua <Data.lua>
local env = {}
local chunk = assert(loadfile(arg[1]))
setfenv(chunk, env)
chunk()
local p = assert(env.GoldForever_Prices, "GoldForever_Prices is set")
assert(p.v == 1, "v stays 1")
local candles = assert(p.candles, "the candles table")
local horde = assert(candles["forever-EU-normal-horde"], "a market by key")
local c = assert(horde[2589], "an item by ID")
assert(c.from == 1796256000, "from, the first day's start")
assert(#c.d == 14, "14 days")
local function same(day, want)
  assert(type(day) == "table" and #day == 5, "five numbers")
  for i = 1, 5 do assert(day[i] == want[i], "number " .. i .. ": " .. tostring(day[i])) end
end
same(c.d[1], { 120, 150, 110, 140, 340 })
for i = 2, 12 do assert(c.d[i] == false, "a missing day is false: " .. i) end
same(c.d[13], { 135, 160, 130, 155, 290 })
same(c.d[14], { 155, 155, 140, 150, 310 })
local edge = assert(horde[14047], "the second item")
same(edge.d[1], { 0, 9007199254740991, 0, 7, 0 })
assert(#edge.d == 14 and edge.d[14] == false, "a last day missing still counts")
local alliance = assert(candles["forever-EU-normal-alliance"][2592], "the second market")
same(alliance.d[14], { 400, 420, 380, 410, 12 })
assert(candles["retail-eu-1084"] == nil, "no retail market in a Forever file")
assert(p.markets["forever-BETA-normal-horde"][2589][1] == 1234, "the prices beside it")
print("ok")
