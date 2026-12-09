module Shapes

abstract type Shape end

struct Circle <: Shape
    r::Float64
end

mutable struct Counter
    n::Int
end

"""
Area of a shape.
"""
function area(c::Circle)
    return pi * c.r^2
end

function inc!(c::Counter)
    c.n += 1
    c
end

macro twice(ex)
    quote
        $ex
        $ex
    end
end

end
