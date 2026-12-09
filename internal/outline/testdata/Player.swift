import Foundation

/// A player.
public struct Player: Codable {
    var name: String
    var score = 0

    init(name: String) {
        self.name = name
    }

    mutating func add(_ n: Int) {
        score += n
    }

    func describe() -> String {
        return "player {\(name)}"
    }
}

protocol Scorer {
    func score() -> Int
}

extension Player: Scorer {
    func score() -> Int { return score }
}

public final class Game {
    @Published var players: [Player] = []

    public static func start(
        with names: [String]
    ) -> Game {
        return Game()
    }
}

enum Level { case easy, hard }
