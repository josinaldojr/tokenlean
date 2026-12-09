package app.data

import kotlinx.coroutines.flow.Flow

/** User row. */
data class User(val id: Int, val name: String)

interface Store<T> {
    fun get(id: Int): T?
}

@Singleton
class Repo(private val db: Db) : Store<User> {
    private val cache = mutableMapOf<Int, User>()

    override fun get(id: Int): User? {
        val tpl = "user-${id}"
        return cache[id] ?: db.find(id)
    }

    suspend fun refresh(
        ids: List<Int>,
        force: Boolean = false,
    ): Flow<User> {
        TODO()
    }

    companion object {
        fun create(): Repo = Repo(Db())
    }
}

object Defaults {
    const val LIMIT = 10
    fun limit() = LIMIT
}

fun List<User>.names(): List<String> = map { it.name }

private fun helper() {
}
