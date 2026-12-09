//! Crate docs.
use std::fmt;

/// A point.
#[derive(Debug, Clone)]
pub struct Point<T> {
    pub x: T,
    pub y: T,
}

pub enum Shape {
    Circle(f64),
    Rect { w: f64, h: f64 },
}

pub trait Area {
    fn area(&self) -> f64;
    fn name(&self) -> &'static str {
        "shape"
    }
}

impl<T: Copy> Point<T> {
    pub fn new(x: T, y: T) -> Self {
        Point { x, y }
    }

    pub fn swap<'a>(&'a self, label: &'a str) -> (&'a str, T) {
        let c = '{';
        let s = "}}";
        (label, self.x)
    }
}

impl fmt::Display for Shape {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        write!(f, "shape")
    }
}

pub mod util {
    pub fn clamp(v: i32) -> i32 {
        v.max(0)
    }
}

pub const MAX: usize = 10;
pub type Id = u64;
struct Unit;

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn it_works() {
        assert_eq!(1, 1);
    }
}
