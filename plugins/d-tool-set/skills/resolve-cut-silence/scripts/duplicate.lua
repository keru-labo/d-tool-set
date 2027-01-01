local p=assert(resolve:GetProjectManager():GetCurrentProject())
local o=assert(p:GetCurrentTimeline())
assert(p:GetName()==project and o:GetName()==original and o:GetUniqueId()==uid,"wrong project/timeline")
assert(tonumber(o:GetSetting("timelineFrameRate"))==fps and tonumber(p:GetSetting("timelineFrameRate"))==fps,"fps")
assert(o:GetStartFrame()==base and o:GetStartTimecode()==tc and o:GetEndFrame()==base+total,"timeline range")
for j=1,p:GetTimelineCount() do assert(p:GetTimelineByIndex(j):GetName()~=name,"already exists") end
local function track(t,i)
 return assert(t:GetItemListInTrack(i==0 and "video" or "audio",math.max(1,i)),"track "..i)
end
local item=assert(track(o,0)[1]:GetMediaPoolItem())
local mid=assert(item:GetUniqueId())
assert(item:GetClipProperty("File Path"):gsub("\\","/"):lower()==path:lower() and tonumber(item:GetClipProperty("FPS"))==fps,"source path/fps")
local function check(c,i,a,b,pos)
 assert(c:GetStart()==pos and c:GetDuration()==b-a and c:GetSourceStartFrame()==a and c:GetSourceEndFrame()==b,"timing "..i.." at "..pos)
 assert(c:GetClipEnabled() and c:GetMediaPoolItem():GetUniqueId()==mid,"source "..i)
 if i>0 then
  local mapping=c:GetSourceAudioChannelMapping():gsub("%s","")
  assert(mapping:find('"channel_idx":['..(2*i-1)..','..(2*i)..']',1,true) and mapping:find('"type":"stereo"',1,true),"audio mapping "..i)
 end
end
local kept={[0]=true}
local links=0
local function inspect(t,first)
 assert(t:GetTrackCount("audio")==n and t:GetStartFrame()==base and t:GetEndFrame()==base+total,"layout")
 for j=2,t:GetTrackCount("video") do assert(#t:GetItemListInTrack("video",j)==0,"extra video") end
 for j=1,t:GetTrackCount("subtitle") do assert(#t:GetItemListInTrack("subtitle",j)==0,"subtitles") end
 local items={}
 for i=0,n do
  local a=track(t,i)
  if first and i>0 and #a==1 then kept[i]=true links=links+1 end
  assert(#a==(kept[i] and 1 or 0),"unexpected original clips "..i)
  if a[1] then
   check(a[1],i,0,total,base)
   if not first and t:GetUniqueId()~=uid then assert(a[1]:GetUniqueId()~=track(o,i)[1]:GetUniqueId(),"shared item") end
   items[#items+1]=a[1]
  end
 end
 return items
end
inspect(o,true)
for _,i in ipairs(voices) do assert(kept[i],"voice missing "..i) end
local clips={}
local length,last=0,-1
for j,s in ipairs(spans) do
 assert(s[1]>last and s[2]>s[1] and s[2]<=total,"span "..j)
 clips[j]={mediaPoolItem=item,startFrame=s[1],endFrame=s[2]}
 length=length+s[2]-s[1]
 last=s[2]
end
assert(length==expected and length>0 and length<total and #clips==count,"plan")
print("READY",name,length,count,links)
if execute then
 local pool=p:GetMediaPool()
 local t=assert(o:DuplicateTimeline(name),"duplicate")
 local tid=assert(t:GetUniqueId())
 assert(tid~=uid and t:GetName()==name and p:SetCurrentTimeline(t),"switch")
 local function guard()
  assert(resolve:GetProjectManager():GetCurrentProject():GetCurrentTimeline():GetUniqueId()==tid and t:GetName()==name and o:GetUniqueId()==uid,"target changed")
 end
 local old=inspect(t,false)
 guard()
 assert(t:DeleteClips(old,false),"clear copy")
 guard()
 assert(t:GetEndFrame()==base,"copy not empty")
 assert(pool:AppendToTimeline(clips),"append")
 guard()
 assert(t:GetEndFrame()==base+length and t:GetTrackCount("audio")==n,"append range")
 local extra={}
 for i=0,n do
  local a=track(t,i)
  assert(#a==count,"append count "..i)
  if not kept[i] then for _,c in ipairs(a) do extra[#extra+1]=c end end
 end
 guard()
 if #extra>0 then assert(t:DeleteClips(extra,false),"clear unused tracks on copy") end
 guard()
 for i=0,n do
  local a=track(t,i)
  assert(#a==(kept[i] and count or 0),"final count "..i)
  local pos=base
  for j,c in ipairs(a) do
   local s=spans[j]
   check(c,i,s[1],s[2],pos)
   if i==0 then assert(#c:GetLinkedItems()==links,"links "..j) end
   pos=pos+s[2]-s[1]
  end
  print("TRACK",i,#a)
 end
 inspect(o,false)
 guard()
 assert(t:GetEndFrame()==base+expected and t:SetCurrentTimecode(tc) and t:GetCurrentTimecode()==tc,"final range")
 print("VERIFIED",name,tid,length,count,links)
end
