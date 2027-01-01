-- Run from the repository root with Lua 5.1 or later.
local scripts = "plugins/d-tool-set/skills/d-resolve-cut-silence/scripts/"
local function read(name)
    local file = assert(io.open(scripts .. name, "r"))
    local content = file:read("*a")
    file:close()
    return content
end

local duplicate = read("duplicate.lua"):gsub("[\r\n]+", " ")
local unpack = table.unpack or unpack
local start, timecode, path = 90000, "01:00:00:00", "C:/media/recording.mkv"
local media = {
    GetUniqueId = function() return "media-id" end,
    GetClipProperty = function(_, key) return ({["File Path"] = path, FPS = "25"})[key] end,
}

local function fixture(options)
    local test = {writes = {}, output = {}}
    options = options or {}

    local function addSpan(timeline, first, last, position, keepEmpty)
        local tracks = {timeline.items.video[1], unpack(timeline.items.audio)}
        for number, track in ipairs(tracks) do
            if number ~= 2 or keepEmpty then
                local index, channel = #track + 1, number - 1
                track[index] = {
                    GetUniqueId = function(self) return self end,
                    GetMediaPoolItem = function() return media end,
                    GetClipEnabled = function() return true end,
                    GetStart = function() return position end,
                    GetDuration = function() return last - first end,
                    GetSourceStartFrame = function() return first end,
                    GetSourceEndFrame = function() return last end,
                    GetSourceAudioChannelMapping = function()
                        return ('{"type":"stereo","channel_idx":[%d,%d]}'):format(channel * 2 - 1, channel * 2)
                    end,
                    GetLinkedItems = function()
                        local links = {}
                        for _, audio in ipairs(timeline.items.audio) do
                            if audio[index] then links[#links + 1] = audio[index] end
                        end
                        return links
                    end,
                }
            end
        end
    end

    local function timeline(id, name)
        local tl = {items = {video = {{}}, audio = {{}, {}, {}}, subtitle = {}}, playhead = "01:00:03:00"}
        function tl:GetUniqueId() return id end
        function tl:GetName() return name end
        function tl:GetSetting() return "25" end
        function tl:GetStartFrame() return start end
        function tl:GetStartTimecode() return timecode end
        function tl:GetCurrentTimecode() return self.playhead end
        function tl:SetCurrentTimecode(value)
            self.playhead = value
            return true
        end
        function tl:GetEndFrame()
            local video = self.items.video[1]
            local last = video[#video]
            return last and (last:GetStart() + last:GetDuration()) or start
        end
        function tl:GetTrackCount(kind) return #self.items[kind] end
        function tl:GetTrackName(kind, index) return kind .. " " .. index end
        function tl:GetItemListInTrack(kind, index) return self.items[kind][index] end
        function tl:DeleteClips(clips, ripple)
            assert(self == test.copy and ripple == false, "unsafe delete")
            test.writes[#test.writes + 1] = "delete"
            local removed = {}
            for _, clip in ipairs(clips) do removed[clip] = true end
            for _, kind in pairs(self.items) do
                for _, track in ipairs(kind) do
                    for i = #track, 1, -1 do
                        if removed[track[i]] then table.remove(track, i) end
                    end
                end
            end
            return true
        end
        return tl
    end

    local original = timeline("original-id", "Original")
    addSpan(original, 0, 100, start, false)
    test.original, test.current = original, original
    function original:DuplicateTimeline(name)
        test.writes[#test.writes + 1] = "duplicate"
        test.copy = timeline("copy-id", name)
        addSpan(test.copy, 0, 100, start, false)
        if options.sharedClip then test.copy.items.video[1][1] = self.items.video[1][1] end
        return test.copy
    end

    local pool = {}
    function pool:AppendToTimeline(clips)
        assert(test.current == test.copy, "unsafe append")
        test.writes[#test.writes + 1] = "append"
        for _, span in ipairs(clips) do
            assert(span.mediaPoolItem == media)
            addSpan(test.copy, span.startFrame, span.endFrame, test.copy:GetEndFrame(), true)
        end
        if options.switchAfterAppend then test.current = original end
        return true
    end

    local project = {}
    function project:GetName() return "Project" end
    function project:GetCurrentTimeline() return test.current end
    function project:GetSetting() return "25" end
    function project:GetTimelineCount() return 1 end
    function project:GetTimelineByIndex() return original end
    function project:GetMediaPool() return pool end
    function project:SetCurrentTimeline(timeline)
        test.current = timeline
        return true
    end
    local manager = {GetCurrentProject = function() return project end}
    test.environment = setmetatable({
        resolve = {GetProjectManager = function() return manager end},
        print = function(...) test.output[#test.output + 1] = {...} end,
    }, {__index = _G})
    return test
end

local function run(test, source)
    if _VERSION == "Lua 5.1" then
        return pcall(setfenv(assert(loadstring(source)), test.environment))
    end
    return pcall(assert(load(source, "resolve-test", "t", test.environment)))
end

local function edit(test, execute, voice)
    local input = ([[
        local execute=%s local project="Project" local original="Original" local uid="original-id"
        local path=%q local name="SilenceCut" local tc=%q local fps=25
        local base=%d local total=100 local n=3 local expected=55 local count=2
        local voices={%d} local spans={{0,25},{70,100}}
    ]]):format(tostring(execute), path, timecode, start, voice or 2)
    return run(test, input .. duplicate)
end

local function expectFailure(test, expected, writes, voice)
    local ok, message = edit(test, true, voice)
    assert(not ok and message:find(expected, 1, true), tostring(message))
    assert(table.concat(test.writes, ",") == writes, "unexpected mutation")
    assert(test.original:GetEndFrame() == start + 100)
end

local inspection = fixture()
assert(run(inspection, read("inspect.lua")))
assert(inspection.output[1][1] == "SOURCE" and inspection.output[1][4] == "original-id")
assert(inspection.output[3][1] == path)
assert(inspection.output[4][1] == "audio1" and inspection.output[4][3] == 0)
assert(inspection.output[6][5]:find("[3,4]", 1, true))
assert(#inspection.writes == 0)

local preflight = fixture()
assert(edit(preflight, false))
assert(preflight.output[1][1] == "READY" and preflight.output[1][3] == 55)
assert(#preflight.writes == 0 and not preflight.copy and preflight.current == preflight.original)

expectFailure(fixture(), "voice missing 1", "", 1)
local wrongMapping = fixture()
wrongMapping.original.items.audio[2][1].GetSourceAudioChannelMapping = function()
    return '{"type":"stereo","channel_idx":[5,6]}'
end
expectFailure(wrongMapping, "audio mapping 2", "")
expectFailure(fixture({sharedClip = true}), "shared item", "duplicate")
expectFailure(fixture({switchAfterAppend = true}), "target changed", "duplicate,delete,append")

local applied = fixture()
local originalClip = applied.original.items.video[1][1]
assert(edit(applied, true))
assert(table.concat(applied.writes, ",") == "duplicate,delete,append,delete")
assert(applied.original:GetEndFrame() == start + 100 and applied.original.items.video[1][1] == originalClip)
assert(applied.current == applied.copy and applied.copy:GetEndFrame() == start + 55)
assert(applied.copy:GetCurrentTimecode() == timecode)
assert(#applied.copy.items.audio[1] == 0)
assert(#applied.copy.items.audio[2] == 2 and #applied.copy.items.audio[3] == 2)
assert(applied.copy.items.video[1][2]:GetStart() == start + 25)
assert(applied.copy.items.video[1][2]:GetSourceStartFrame() == 70)
assert(applied.output[#applied.output][1] == "VERIFIED")

print("Resolve Lua tests passed")
