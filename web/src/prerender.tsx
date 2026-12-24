import { renderToString } from 'react-dom/server'
import { StaticRouter } from 'react-router-dom'
import { LandingPage } from './pages/Landing'

export const landing = () => renderToString(<StaticRouter location="/"><LandingPage /></StaticRouter>)
