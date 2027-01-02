local scene = dzs.scene("harmonics")
local a = scene:parameter {
    id = "amplitude", label = "振幅", kind = "number",
    default = 0.30, min = 0, max = 1, mode = "rebuild"
}

local path = scene:curve {
    id = "orbit", samples = 512, closed = true,
    range = {0, 2 * math.pi}, stroke = "#61DAFB", width = 3,
    point = function(t)
        return math.cos(t) + a * math.cos(6 * t),
               math.sin(t) + a * math.sin(6 * t)
    end
}
path:draw { id = "trace", duration_ms = 2400 }
