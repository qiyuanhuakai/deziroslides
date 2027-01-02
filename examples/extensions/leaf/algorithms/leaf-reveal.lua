local function generate(input)
    local labels, events = {}, {}
    for i, leaf in ipairs(input.leaves) do
        local key = "leaf/" .. leaf.id
        labels[i] = { id = key, text = leaf.label,
                      x = 0, y = (i - 1) * input.gap, visible = false }
        events[i] = {
            id = "show/" .. leaf.id, kind = "value.set",
            target = { entity = key, field = "visible" }, value = true,
            milestone = "group/" .. (1 + (i - 1) // input.group_size)
        }
    end
    return { initial = { labels = labels }, events = events }
end
return { generate = generate }
