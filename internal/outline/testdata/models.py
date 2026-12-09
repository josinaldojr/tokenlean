"""Models module."""
import dataclasses
from typing import Optional


@dataclasses.dataclass
class User:
    """A user."""

    name: str
    age: int = 0

    def greet(self, other: "User") -> str:
        text = "{} says hi to {}".format(self.name, other.name)
        return text

    @property
    def is_adult(self) -> bool:
        return self.age >= 18

    @staticmethod
    def parse(
        raw: str,
        strict: bool = False,
    ) -> Optional["User"]:
        return None

    class Meta:
        ordering = ["name"]

        def label(self):
            return "meta"


async def fetch_all(urls):
    async def inner(u):
        return u

    return [await inner(u) for u in urls]


def helper(): return 1


if __name__ == "__main__":
    print(User("a"))
