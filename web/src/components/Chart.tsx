import { useEffect, useMemo, useRef, useState } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, LineChart } from 'echarts/charts'
import { AriaComponent, DataZoomComponent, GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { BarChart3, Table2 } from 'lucide-react'

echarts.use([BarChart, LineChart, AriaComponent, DataZoomComponent, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])
import { Button, DataTable } from './ui'

const palette = ['#44d7b6', '#73a6ff', '#ffb86b', '#c792ea', '#ff7b8b', '#65c7f7', '#a3d635', '#f7d070']
export const colorFor = (label: string): string => { let hash = 0; for (const char of label) hash = (hash * 31 + char.charCodeAt(0)) >>> 0; return palette[hash % palette.length] ?? '#44d7b6' }

export interface ChartSeries { name: string; data: (number | null)[]; color?: string; stack?: string; type?: 'line' | 'bar' }
export function AnalyticsChart({ title, labels, series, height = 300, valueFormatter = (value) => String(value), tableHeaders = ['Series', ...series.map((item) => item.name)] }: { title: string; labels: string[]; series: ChartSeries[]; height?: number; valueFormatter?: (value: number) => string; tableHeaders?: string[] }) {
  const element = useRef<HTMLDivElement>(null)
  const chart = useRef<echarts.ECharts | null>(null)
  const [table, setTable] = useState(false)
  const [isDark, setIsDark] = useState(() => document.documentElement.classList.contains('dark'))
  useEffect(() => {
    const observer = new MutationObserver(() => setIsDark(document.documentElement.classList.contains('dark')))
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
    return () => observer.disconnect()
  }, [])
  const options = useMemo(() => ({ labels, series }), [labels, series])
  useEffect(() => {
    if (!element.current || table) return
    chart.current = echarts.init(element.current, undefined, { renderer: 'canvas' })
    const dark = isDark
    const text = dark ? '#9aa8b8' : '#59687a'
    const line = dark ? '#263241' : '#dfe5ec'
    chart.current.setOption({
      animation: !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
      aria: { enabled: true, decal: { show: true }, description: title },
      color: series.map((item) => item.color ?? colorFor(item.name)),
      grid: { top: 44, left: 58, right: 18, bottom: labels.length > 20 ? 64 : 36 },
      legend: { top: 0, type: 'scroll', textStyle: { color: text, fontSize: 11 }, pageTextStyle: { color: text }, icon: 'roundRect', itemWidth: 10, itemHeight: 4 },
      tooltip: { trigger: 'axis', confine: true, backgroundColor: dark ? '#151e29' : '#ffffff', borderColor: line, textStyle: { color: dark ? '#e8edf3' : '#15202b', fontSize: 12 }, valueFormatter: (value: number | string) => typeof value === 'number' ? valueFormatter(value) : '—' },
      xAxis: { type: 'category', data: labels, axisLine: { lineStyle: { color: line } }, axisTick: { show: false }, axisLabel: { color: text, fontSize: 10, hideOverlap: true } },
      yAxis: { type: 'value', splitLine: { lineStyle: { color: line, opacity: .65 } }, axisLabel: { color: text, fontSize: 10, formatter: (value: number) => valueFormatter(value) } },
      dataZoom: labels.length > 30 ? [{ type: 'inside', start: Math.max(0, 100 - 3000 / labels.length), end: 100 }, { type: 'slider', height: 16, bottom: 4, borderColor: line, textStyle: { color: text } }] : undefined,
      series: series.map((item) => ({ name: item.name, type: item.type ?? 'line', data: item.data, stack: item.stack, smooth: false, showSymbol: false, connectNulls: false, emphasis: { focus: 'series' }, lineStyle: { width: 2 }, areaStyle: item.stack ? { opacity: .14 } : undefined, barMaxWidth: 32 })),
    })
    const resize = new ResizeObserver(() => chart.current?.resize())
    resize.observe(element.current)
    return () => { resize.disconnect(); chart.current?.dispose(); chart.current = null }
  }, [options, table, title, valueFormatter, labels, series, isDark])
  return <div className="chart-container"><div className="chart-toolbar"><span>{title}</span><Button variant="ghost" size="sm" aria-label={table ? 'Show chart' : 'Show accessible data table'} onClick={() => setTable(!table)}>{table ? <BarChart3 size={16} /> : <Table2 size={16} />}</Button></div>{table ? <DataTable caption={title} headers={tableHeaders}>{labels.map((label, index) => <tr key={label}><td>{label}</td>{series.map((item) => <td key={item.name}>{item.data[index] == null ? '—' : valueFormatter(item.data[index] as number)}</td>)}</tr>)}</DataTable> : <div ref={element} style={{ height }} role="img" aria-label={title} />}</div>
}
