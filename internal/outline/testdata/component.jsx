import React from 'react';

// Card renders a card.
export function Card({ title, children }) {
  const style = { color: 'red' };
  return (
    <div style={style}>
      <h1>{title}</h1>
      {children}
    </div>
  );
}

export class Counter extends React.Component {
  state = { n: 0 };

  inc() {
    this.setState({ n: this.state.n + 1 });
  }

  render() {
    return <button onClick={() => this.inc()}>{this.state.n}</button>;
  }
}

const Memo = React.memo(function Memo() {
  return null;
});

module.exports = { Card };
