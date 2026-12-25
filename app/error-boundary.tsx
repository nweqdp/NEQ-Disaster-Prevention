import {Component,type ErrorInfo,type ReactNode} from 'react';

type Props={children:ReactNode};
type State={failed:boolean};

// Feed processing continues in Go even if a browser component rejects a
// malformed optional field. This prevents a white/black blank application.
export default class ErrorBoundary extends Component<Props,State>{
 state:State={failed:false};
 static getDerivedStateFromError():State{return {failed:true}}
 componentDidCatch(error:Error,info:ErrorInfo){console.error('NEQ display error',error,info)}
 render(){
  if(this.state.failed)return <main className="map-only"><section className="map-loading" role="alert"><strong>Display recovered safely.</strong><p>An incoming report had incomplete display data. Background monitoring is still running.</p><button onClick={()=>this.setState({failed:false})}>Try display again</button></section></main>;
  return this.props.children;
 }
}
