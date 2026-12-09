module Lib (area, Shape(..)) where

import Data.List (sort)

-- | A shape.
data Shape
  = Circle Double
  | Rect Double Double
  deriving (Show, Eq)

class HasArea a where
  areaOf :: a -> Double

instance HasArea Shape where
  areaOf (Circle r) = pi * r * r
  areaOf (Rect w h) = w * h

-- | Area of a shape.
area :: Shape -> Double
area s = case s of
  Circle r -> pi * r * r
  Rect w h -> w * h

sorted :: Ord a => [a] -> [a]
sorted = sort

type Name = String
