defmodule Bank.Account do
  @moduledoc "An account."
  use GenServer

  @doc "Opens an account."
  @spec open(integer) :: {:ok, pid}
  def open(initial) do
    GenServer.start_link(__MODULE__, initial)
  end

  def balance(pid), do: GenServer.call(pid, :balance)

  defp validate(n) when n > 0 do
    if n > 100 do
      :big
    else
      :ok
    end
  end

  defmacro unless_zero(n, do: block) do
    quote do
      if unquote(n) != 0, do: unquote(block)
    end
  end

  defmodule Inner do
    def hi, do: :hi
  end
end
