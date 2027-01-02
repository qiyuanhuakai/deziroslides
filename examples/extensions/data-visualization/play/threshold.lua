local function update(input, state, event)
    local alpha, n = {}, 0
    for i, value in ipairs(input.values) do
        local visible = value >= event.value
        alpha[i] = visible and 1 or 0.2
        if visible then n = n + 1 end
    end
    return { state = { threshold = event.value },
             patch = { ["points.opacity"] = alpha, ["summary.count"] = n } }
end
return { update = update }
