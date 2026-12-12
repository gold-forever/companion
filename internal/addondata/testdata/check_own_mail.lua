-- Loads a Data.lua the companion wrote with the account's characters, with nothing else in reach, and
-- asks the addon's mail matching (GoldForever/Recording/Mail.lua, the same from addon-v0.25.0 on) which
-- addresses are your own on Forever, where the game's realm is "".
-- Run: luajit check_own_mail.lua <Data.lua>
local env = {}
local chunk = assert(loadfile(arg[1]))
setfenv(chunk, env)
chunk()
local F = { characters = "characters", realm = "realm", name = "name" }

-- From Mail.lua: same, listed and the companion's half of ownCharacter, Encode.text left out.
local function same(a, b)
	local function plain(s)
		return string.lower((string.gsub(s or "", "[%s%-]", "")))
	end
	return plain(a) == plain(b)
end
local function listed()
	local data = env.GoldForever_Prices
	local list = type(data) == "table" and data[F.characters]
	return type(list) == "table" and list or {}
end
local function ownCharacter(me, address)
	local name, realm = string.match(type(address) == "string" and address or "", "^([^%-]+)%-?(.*)$")
	if not me or not name or (realm ~= "" and not same(realm, me.realm)) or same(name, me.name) then
		return nil
	end
	for _, c in ipairs(listed()) do
		local cName, cRealm = type(c) == "table" and c[F.name], type(c) == "table" and c[F.realm]
		if type(cName) == "string" and type(cRealm) == "string" and same(cName, name) and same(cRealm, me.realm) then
			return cName .. "-" .. cRealm
		end
	end
end

local me = { name = "Goldsmith", realm = "" }
assert(ownCharacter(me, "Bankalt") == "Bankalt-", "an alt on another WoW account is your own")
assert(ownCharacter(me, "bank alt") == "Bankalt-", "as a mail address compares")
assert(ownCharacter(me, "Stranger") == nil, "anyone else is not")
assert(ownCharacter(me, "Goldsmith") == nil, "nor yourself")
assert(ownCharacter({ name = "Goldsmith", realm = "Soulseeker" }, "Bankalt") == nil, "nor on a named realm")
print("ok")
