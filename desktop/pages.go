package main

import (
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"strings"
	"time"
)

const script = `document.getElementById("copy").onclick=async function(){const o=document.getElementById("said");try{const t=await(await fetch("/report.txt")).text();if(t.length>150000){o.textContent="The log is too long to copy. Download the file and attach that.";return}await navigator.clipboard.writeText(t);o.textContent="Copied. Now paste it into Claude."}catch(e){o.textContent="Copying didn't work. Download the file instead."}}`

var scriptHash = func() string { h := sha256.Sum256([]byte(script)); return base64.StdEncoding.EncodeToString(h[:]) }()

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"stamp": stamp,
	"clock": func(ms int64) string { return time.UnixMilli(ms).Format("15:04:05") },
	"first": func(s string) string { l, _, _ := strings.Cut(s, "\n"); return l },
}).Parse(`
{{define "top"}}<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Loctamp</title><style>
*{box-sizing:border-box}body{margin:0;background:#fff;color:#222;font:16px/1.45 system-ui,"Segoe UI",sans-serif;padding-bottom:88px}
main{max-width:720px;margin:0 auto;padding:32px 24px}h1{font-size:28px;line-height:1.2;margin:0 0 16px}h2{font-size:18px;margin:28px 0 8px}p{margin:8px 0}
.g{color:#555}.s{font-size:14px}.box{border:1.5px solid #222;border-radius:12px;padding:18px}.soft{background:#eee;border-radius:12px;padding:14px 16px;margin:12px 0;display:block;color:#222;text-decoration:none}
button,.btn{display:block;width:100%;min-height:48px;margin-top:12px;padding:10px 14px;border:1.5px solid #222;border-radius:12px;background:#fff;color:#222;font:600 15px system-ui,"Segoe UI",sans-serif;text-align:center;text-decoration:none;cursor:pointer}
.d{background:#222;color:#fff}button:focus-visible,a:focus-visible,input:focus-visible,textarea:focus-visible{outline:3px solid #4a7dc9;outline-offset:2px}
.row{display:flex;justify-content:space-between;gap:16px;padding:11px 0;border-bottom:1px solid #bbb}.row b{text-align:right;overflow-wrap:anywhere}
.ev{display:grid;grid-template-columns:76px minmax(0,1fr);gap:12px;padding:12px 0;border-bottom:1px solid #bbb;color:#222;text-decoration:none;align-items:center}.ev b,.ev .s{display:block;overflow-wrap:anywhere}
.pills{display:flex;flex-wrap:wrap;gap:8px;margin:12px 0}.pills a,.pills button,.pills span{width:auto;min-height:40px;margin:0;padding:8px 15px;border:1.5px solid #222;border-radius:20px;color:#222;text-decoration:none;font-weight:600;font-size:14px;background:#fff}.pills .on,.pills input:checked+span{background:#222;color:#fff}
.pills label{display:flex}.pills input{position:absolute;opacity:0}.pills input:focus-visible+span{outline:3px solid #4a7dc9;outline-offset:2px}
.tick{display:flex;gap:14px;align-items:center;padding:9px 0;border-bottom:1px solid #ccc}.tick:last-child{border:0}.tick input{width:22px;height:22px;accent-color:#222;flex:none}.tick .s{display:block}
input[type=text],textarea{width:100%;padding:12px;border:1.5px solid #222;border-radius:12px;font:15px system-ui,"Segoe UI",sans-serif;color:#222;background:#fff}textarea{min-height:96px}
progress{width:100%;height:12px;accent-color:#222}nav{position:fixed;bottom:0;left:0;right:0;background:#fff;border-top:1.5px solid #222}nav div{max-width:720px;margin:0 auto;display:grid;grid-template-columns:repeat(4,1fr)}
nav a{padding:19px 4px;text-align:center;color:#222;text-decoration:none;font-size:14px}nav .on{font-weight:700;background:#eee}.any{overflow-wrap:anywhere}
</style></head><body><main>{{end}}
{{define "end"}}</main>{{if .Started}}<nav><div><a href="/"{{if eq .Page "home"}} class="on"{{end}}>Home</a><a href="/log"{{if eq .Page "log"}} class="on"{{end}}>Log</a><a href="/connections"{{if eq .Page "connections"}} class="on"{{end}}>Connections</a><a href="/report"{{if eq .Page "report"}} class="on"{{end}}>Report</a></div></nav>{{end}}</body></html>{{end}}

{{define "setup"}}{{template "top" .}}<h1>Record this computer</h1><p class="g">Choose how long, and what to record.</p>
<form method="post" action="/do"><input type="hidden" name="do" value="start">
<div class="pills"><label><input type="radio" name="days" value="7"{{if eq .Days 7}} checked{{end}}><span>1 week</span></label><label><input type="radio" name="days" value="30"{{if eq .Days 30}} checked{{end}}><span>1 month</span></label><label><input type="radio" name="days" value="365"{{if eq .Days 365}} checked{{end}}><span>1 year</span></label></div>
<div class="box">{{$on := .On}}{{range .Items}}<label class="tick"><input type="checkbox" name="kind" value="{{.Kind}}"{{if index $on .Kind}} checked{{end}}><span><b>{{.Name}}</b><span class="g s">{{.Text}}</span></span></label>{{end}}</div>
<h2><label for="f">Folders to watch for file changes</label></h2><textarea id="f" name="folders" spellcheck="false">{{.Folders}}</textarea><p class="g s">One full folder path on each line.</p>
<p class="g s">Never records what you type, your passwords, your screen or your messages.</p>
<button class="d" name="which" value="all">Log all events</button><button name="which" value="ticked">Log only what I ticked</button></form>{{template "end" .}}{{end}}

{{define "home"}}{{template "top" .}}<div class="box"><h1>{{if .On}}{{if .All}}Logging all events{{else}}Logging chosen events{{end}}{{else}}Logging is off{{end}}</h1>
{{if .On}}<p>In the background, day {{.Day}} of {{.Days}}</p><progress value="{{.Day}}" max="{{.Days}}"></progress><p class="g s">Ends {{.End}}</p>
<form method="post" action="/do"><button name="do" value="stop">Stop logging</button></form>{{else}}<p>Nothing is being recorded</p>
<form method="post" action="/do"><input type="hidden" name="which" value="all"><button class="d" name="do" value="start">Log all events</button></form>{{end}}</div>
{{if not .On}}<a class="btn" href="/setup">Change length or what to record</a>{{end}}
{{if .On}}{{if or (not .Auto) .Need}}<h2>Finish setup</h2>{{end}}
{{if not .Auto}}<form method="post" action="/do"><input type="hidden" name="v" value="on"><button name="do" value="auto">Start Loctamp when I sign in</button></form><p class="g s">First put the Loctamp file somewhere it can stay. Logging stops if you move it.</p>{{end}}
{{if .Need}}<p class="soft">{{.Need}}</p>{{end}}{{end}}
<h2>Right now</h2><div class="row"><span>Incoming connections</span><b>{{range .S.Incoming}}{{.}}<br>{{else}}None{{end}}</b></div>
<div class="row"><span>Remote access that is on</span><b>{{range .S.Remote}}{{.}}<br>{{else}}None found{{end}}</b></div><div class="row"><span>Devices seen on your network</span><b>{{.Devices}}</b></div>
<h2>Needs a look</h2>{{range .Look}}<a class="soft" href="/event?id={{.ID}}"><b>{{.Title}}</b><br><span class="g s">{{stamp .TS}} {{first .Info}}</span></a>{{else}}<p class="g">Nothing so far.</p>{{end}}
<h2>This program</h2>{{if .Auto}}<form method="post" action="/do"><input type="hidden" name="v" value="off"><button name="do" value="auto">Don't start when I sign in</button></form>{{end}}<form method="post" action="/do"><button name="do" value="quit">Close Loctamp</button></form>{{template "end" .}}{{end}}

{{define "log"}}{{template "top" .}}<h1>Event log</h1><div class="pills">{{$k := .K}}{{range .Kinds}}<a href="/log?k={{.}}"{{if eq . $k}} class="on"{{end}}>{{if .}}{{.}}{{else}}All{{end}}</a>{{end}}</div>
{{range .DaysList}}<h2 class="g">{{.Name}}</h2>{{range .Ev}}<a class="ev" href="/event?id={{.ID}}"><span class="g s">{{clock .TS}}</span><span><b>{{.Title}}</b><span class="g s">{{first .Info}}</span></span></a>{{end}}{{else}}<p class="g">No events yet.</p>{{end}}
{{if .More}}<a class="btn" href="/log?k={{.K}}&amp;n={{.Next}}">Show more</a>{{end}}{{template "end" .}}{{end}}

{{define "event"}}{{template "top" .}}<p><a href="/log" style="color:#222;font-weight:600">Back to log</a></p><h1>{{.E.Title}}</h1>{{range .Info}}<p class="any">{{.}}</p>{{end}}
<div class="row"><span class="g">Time</span><b>{{stamp .E.TS}}</b></div>{{if .E.Lock}}<div class="row"><span class="g">Computer was</span><b>{{.E.Lock}}</b></div>{{end}}
<div class="soft"><b>What this means</b><br>{{.Means}}</div>
<form method="post" action="/do"><input type="hidden" name="do" value="answer"><input type="hidden" name="id" value="{{.E.ID}}"><h2>Was this you?</h2><div class="pills">{{$a := .A.Answer}}
<label><input type="radio" name="answer" value="Yes"{{if eq $a "Yes"}} checked{{end}}><span>Yes</span></label><label><input type="radio" name="answer" value="No"{{if eq $a "No"}} checked{{end}}><span>No</span></label><label><input type="radio" name="answer" value="Not sure"{{if eq $a "Not sure"}} checked{{end}}><span>Not sure</span></label></div>
<h2><label for="n">Your note</label></h2><textarea id="n" name="note" placeholder="What were you doing, and who was near the computer?">{{.A.Note}}</textarea><button class="d">Save answer</button></form>{{template "end" .}}{{end}}

{{define "devs"}}{{range .}}<div class="row"><span><b style="text-align:left">{{index . 0}}</b><br><span class="g s">{{index . 2}} last seen {{index . 3}}</span></span><b>{{index . 1}}</b></div>{{else}}<p class="g">None recorded.</p>{{end}}{{end}}
{{define "connections"}}{{template "top" .}}<h1>Connections</h1>
<div class="row"><span>Wi-Fi network</span><b>{{if .S.SSID}}{{.S.SSID}}{{else}}Not connected, or not available{{end}}</b></div><div class="row"><span>Router MAC</span><b>{{if .S.RouterMAC}}{{.S.RouterMAC}}{{else}}Not available{{end}}</b></div>
<h2>Devices seen on your network</h2><p class="g s">Only devices this computer has exchanged data with. Your router's device list may show more.</p>{{template "devs" .Net}}
<h2>Bluetooth devices</h2>{{template "devs" .BT}}
<div class="soft"><b>What a MAC address tells you</b><br>It identifies a device, not a person. Phones often use random ones, and a MAC address can be faked. Devices connecting over the internet never show theirs.</div>
<h2>Devices you added</h2>{{template "devs" .Me}}<form method="post" action="/do"><p><label>Device name<input type="text" name="name"></label></p><p><label>MAC address, such as 1A:2B:3C:4D:5E:6F<input type="text" name="mac" required pattern="\s*([0-9A-Fa-f]{2}[:\-]){5}[0-9A-Fa-f]{2}\s*"></label></p><button name="do" value="device">Add a device from the router</button></form>{{template "end" .}}{{end}}

{{define "report"}}{{template "top" .}}<h1>Report for Claude</h1><p class="g">When recording ends, copy this and paste it into Claude. You can also make one earlier.</p>
<div class="box"><b>What it contains</b><br>A prompt asking Claude to look for signs of access or changes, then all {{.N}} events with their date and time, your answers and notes, and the devices with their MAC addresses.</div>
<form method="post" action="/do"><input type="hidden" name="do" value="options"><label class="tick"><input type="checkbox" name="hide"{{if .Hide}} checked{{end}}><span>Hide Wi-Fi names</span></label><label class="tick"><input type="checkbox" name="marked"{{if .Marked}} checked{{end}}><span>When copying or downloading, only events I marked "No" or "Not sure"</span></label><button>Keep these choices</button></form>
<button class="d" id="copy" type="button">Copy prompt and log</button><p id="said" role="status"></p><a class="btn" href="/report.txt?save=1">Download the file</a><a class="btn" href="/save">Save recording automatically</a><script>{{.Script}}</script>{{template "end" .}}{{end}}

{{define "save"}}{{template "top" .}}<p><a href="/report" style="color:#222;font-weight:600">Back to report</a></p><h1>Save recording</h1>
<form method="post" action="/do"><input type="hidden" name="do" value="save"><h2><label for="d">Where to save</label></h2><input id="d" type="text" name="dir" value="{{.Dir}}" required spellcheck="false"><p class="g s">Write the full folder path. It can be a USB drive or a cloud folder.</p>
<h2>Save automatically</h2><div class="pills"><label><input type="radio" name="every" value="1"{{if eq .Every 1}} checked{{end}}><span>Daily</span></label><label><input type="radio" name="every" value="7"{{if eq .Every 7}} checked{{end}}><span>Weekly</span></label><label><input type="radio" name="every" value="0"{{if eq .Every 0}} checked{{end}}><span>Off</span></label></div>
<div class="row"><span class="g">File name</span><b>{{.Name}}</b></div><div class="row"><span class="g">Last saved</span><b>{{.Last}}</b></div>{{if .Err}}<p class="soft"><b>The last save failed</b><br>{{.Err}}</p>{{end}}
<p class="soft">Keep a copy off this computer. Anyone who can use it could delete the file.</p><button class="d">Save now</button></form>
<h2>Delete the log</h2><p class="g s any">The log itself is in {{.Where}}</p><form method="post" action="/do"><label class="tick"><input type="checkbox" name="sure" value="yes" required><span>Delete every event. This can't be undone.</span></label><button name="do" value="clear">Delete the log</button></form>{{template "end" .}}{{end}}
`))
