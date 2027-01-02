-- The coordinates in results.json are in slide pixels.
local data = dzs.dataset("results")
local s = dzs.scene("overview", {title="Two groups"})
s:text { id="title", text="Current and reference groups", x=96, y=60,
         w=1090, h=80, font_size=46, weight=700 }
s:path { id="axis", points={104,190,104,548,1174,548}, stroke="#5E7B9C", width=2 }
local points = s:batch("circle", {
    id="observations", data=data, key="row_id", role="data-point",
    group_by="group", x="x", y="y", radius=9, fill="#61DAFB"
})
points:bind { opacity="selected ? 1 : 0.2" }
s:select { role="data-point", group="control", min=1 }:style { fill="#99AFC9" }
s:step("explain")
s:text { id="legend", text="Cyan marks show current results. Gray marks show the reference group.",
         role="label", x=104, y=616, w=1110, h=60, font_size=26, color="#C8DBF1" }
s:select {role="label", step_id="explain", min=1, max=1}:translate(0,-12)
