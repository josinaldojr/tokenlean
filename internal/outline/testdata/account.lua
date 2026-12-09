-- Account module.
local Account = {}
Account.__index = Account

-- Creates an account.
function Account.new(balance)
  local self = setmetatable({}, Account)
  self.balance = balance
  return self
end

function Account:deposit(n)
  if n > 0 then
    self.balance = self.balance + n
  end
  return self.balance
end

local function helper(x) return x * 2 end

local handler = function(evt)
  for i = 1, 3 do
    print(i)
  end
end

return Account
