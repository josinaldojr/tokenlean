package bank

import scala.collection.mutable

/** An account. */
sealed trait Account {
  def balance: Double
}

case class Savings(owner: String, balance: Double) extends Account {
  def deposit(n: Double): Savings = {
    val msg = s"deposit {$n}"
    copy(balance = balance + n)
  }

  private def audit(): Unit = {
    println("}")
  }
}

object Bank {
  def open(
      owner: String,
      initial: Double
  ): Savings = Savings(owner, initial)

  def total(xs: Seq[Account]) = xs.map(_.balance).sum
}

enum Level {
  case Low, High
}
