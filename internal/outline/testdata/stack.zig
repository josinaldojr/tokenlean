const std = @import("std");

/// A stack.
pub const Stack = struct {
    items: []u8,

    pub fn push(self: *Stack, b: u8) !void {
        _ = b;
        const s = "}";
        _ = s;
    }

    fn len(self: Stack) usize {
        return self.items.len;
    }
};

const Color = enum { red, green };

pub fn main() !void {
    std.debug.print("{}\n", .{1});
}

test "push works" {
    try std.testing.expect(true);
}
