<?php
namespace App\Service;

use App\Model\User;

/**
 * Handles users.
 */
final class UserService
{
    private string $tpl = '{not a block}';

    public function __construct(private Repo $repo)
    {
    }

    public function find(int $id): ?User
    {
        if ($id < 0) {
            return null;
        }
        return $this->repo->find($id);
    }

    public static function make(
        Repo $repo,
        array $opts = [],
    ): self {
        return new self($repo);
    }

    abstract protected function hook(): void;
}

interface Greeter
{
    public function greet(string $n): string;
}

trait Loggable
{
    public function log(string $m): void
    {
        echo "{$m}";
    }
}

function helper(int $x): int
{
    return $x * 2;
}
