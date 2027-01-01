local p=assert(resolve:GetProjectManager():GetCurrentProject())
local o=assert(p:GetCurrentTimeline())
print("SOURCE",p:GetName(),o:GetName(),o:GetUniqueId(),o:GetSetting("timelineFrameRate"),o:GetStartTimecode(),o:GetStartFrame(),o:GetEndFrame()-o:GetStartFrame())
for _,kind in ipairs({"video","audio","subtitle"}) do
 for i=1,o:GetTrackCount(kind) do
  local a=o:GetItemListInTrack(kind,i) or {}
  local c=a[1]
  print(kind..i,o:GetTrackName(kind,i),#a)
  if c and kind~="subtitle" then
   local item=c:GetMediaPoolItem()
   print(item and item:GetClipProperty("File Path"),c:GetSourceStartFrame(),c:GetSourceEndFrame(),c:GetClipEnabled(),kind=="audio" and c:GetSourceAudioChannelMapping() or "")
  end
 end
end
