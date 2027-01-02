-- Input rows carry opaque identity keys. Equal elements never swap.
local function generate(input)
    local order,values,events={},{},{}
    for i,v in ipairs(input.items) do
        order[i]=v.id
        values[v.id]=v.value
    end
    local function event(kind,a,b)
        local current={}
        for i,v in ipairs(order) do current[i]=v end
        events[#events+1]={kind=kind,a=a,b=b,order=current}
    end
    local function compare(j)
        local a,b=order[j-1],order[j]
        event("compare",a,b)
        if values[a]<=values[b] then return false end
        order[j-1],order[j]=b,a
        event("move",a,b)
        return true
    end
    if input.method=="bubble" then
        for i=1,#order-1 do
            for j=#order,i+1,-1 do compare(j) end
            event("insert",order[i])
        end
    else
        for i=2,#order do
            local id=order[i]
            for j=i,2,-1 do
                if not compare(j) then break end
            end
            event("insert",id)
        end
    end
    event("done")
    return events
end
return {generate=generate}
