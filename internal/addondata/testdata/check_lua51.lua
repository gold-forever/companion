-- Loads a Data.lua in Lua 5.1, with nothing else in reach, and counts what the addon reads of it.
-- Run: lua5.1 check_lua51.lua <Data.lua>
local env = {}
local chunk = assert(loadfile(arg[1]))
setfenv(chunk, env)
chunk()
local p = assert(env.GoldForever_Prices, "GoldForever_Prices is set")
assert(p.v == 1, "v stays 1")
local function count(t, depth)
  local n = 0
  for _, v in pairs(t) do
    if depth > 1 then n = n + count(v, depth - 1) else n = n + 1 end
  end
  return n, depth
end
local markets = 0
for _ in pairs(p.markets) do markets = markets + 1 end
io.write(string.format("markets %d items %d candles %d plans %d\n",
  markets, count(p.markets, 2), count(p.candles or {}, 2), count(p.plans or {}, 2)))
