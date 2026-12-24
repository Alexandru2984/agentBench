import { useEffect, useRef, useState } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, LineChart } from 'echarts/charts'
import { AriaComponent, DataZoomComponent, GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { BarChart3, Table2 } from 'lucide-react'
import { Button, DataTable } from './ui'
import { tr } from '../lib/translate'

echarts.use([BarChart, LineChart, AriaComponent, DataZoomComponent, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

// Checked for contrast and color-vision deficiencies in this order on both
// surfaces. Series take slots by position, so keep the order of categories.
const palettes = {
  light: ['#257de0', '#f47230', '#00b894', '#f2a600', '#ee7fac', '#008a17', '#6a4ce2', '#ec4647'],
  dark: ['#338ced', '#e76624', '#00a888', '#d28e05', '#e24d8b', '#0aac23', '#9887ef', '#eb6263'],
}
export const seriesColor = (position: number, dark: boolean) => palettes[dark ? 'dark' : 'light'][position % palettes.light.length]!

const isDark = () => document.documentElement.classList.contains('dark')

export interface ChartSeries { name: string; data: (number | null)[]; stack?: string; type?: 'line' | 'bar' }

export function AnalyticsChart({ title, labels, series, height = 300, valueFormatter = String, sparse = false, max, tableHeaders = [tr('Series'), ...series.map((item) => item.name)] }: { title: string; labels: string[]; series: ChartSeries[]; height?: number; /** Series that were measured at different moments: mark each point and join them. */ sparse?: boolean; max?: number; valueFormatter?: (value: number) => string; tableHeaders?: string[] }) {
  const element = useRef<HTMLDivElement>(null)
  const chart = useRef<echarts.ECharts | null>(null)
  const [table, setTable] = useState(false)
  const [dark, setDark] = useState(isDark)
  useEffect(() => {
    const observer = new MutationObserver(() => setDark(isDark()))
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    if (!element.current || table) return
    const instance = echarts.init(element.current, undefined, { renderer: 'canvas' })
    chart.current = instance
    const resize = new ResizeObserver(() => instance.resize())
    resize.observe(element.current)
    return () => { resize.disconnect(); instance.dispose(); chart.current = null }
  }, [table])

  useEffect(() => {
    if (!chart.current) return
    const style = getComputedStyle(document.documentElement)
    const token = (name: string) => `rgb(${style.getPropertyValue(name).trim().replaceAll(' ', ',')})`
    const [ink, muted, line, panel] = [token('--ink'), token('--muted'), token('--line'), token('--panel')]
    const text = { fontFamily: getComputedStyle(document.body).fontFamily, fontSize: 12 }
    const zoom = labels.length > 100
    chart.current.setOption({
      animation: !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
      animationDuration: 300,
      textStyle: text,
      aria: { enabled: true, description: title },
      color: series.map((_, position) => seriesColor(position, dark)),
      grid: { top: series.length > 1 ? 36 : 12, left: 4, right: 8, bottom: zoom ? 44 : 4, containLabel: true },
      legend: { show: series.length > 1, top: 0, left: 0, type: 'scroll', textStyle: { ...text, color: muted }, pageTextStyle: { color: muted }, icon: 'roundRect', itemWidth: 10, itemHeight: 10, itemGap: 16 },
      tooltip: { trigger: 'axis', confine: true, backgroundColor: panel, borderColor: line, textStyle: { ...text, color: ink }, valueFormatter: (value: number | string) => typeof value === 'number' ? valueFormatter(value) : '—' },
      xAxis: { type: 'category', data: labels, axisLine: { lineStyle: { color: line } }, axisTick: { show: false }, axisLabel: { ...text, color: muted, hideOverlap: true } },
      yAxis: { type: 'value', max, splitNumber: 4, splitLine: { lineStyle: { color: line, opacity: .7 } }, axisLabel: { ...text, color: muted, formatter: (value: number) => valueFormatter(value) } },
      dataZoom: zoom ? [{ type: 'inside' }, { type: 'slider', height: 18, bottom: 6, borderColor: line, fillerColor: 'transparent', brushSelect: false, textStyle: { color: muted }, dataBackground: { lineStyle: { color: line }, areaStyle: { color: line } }, selectedDataBackground: { lineStyle: { color: muted }, areaStyle: { color: muted, opacity: .2 } }, handleStyle: { color: panel, borderColor: muted }, moveHandleStyle: { color: line }, emphasis: { handleStyle: { borderColor: ink }, moveHandleStyle: { color: muted } } }] : [],
      series: series.map((item) => ({
        name: item.name, type: item.type ?? 'line', data: item.data, stack: item.stack, smooth: false, showSymbol: sparse || item.data.length < 2, symbolSize: 8, connectNulls: sparse,
        emphasis: { focus: 'series' }, lineStyle: { width: 2 }, areaStyle: item.stack ? { opacity: .16 } : undefined,
        barMaxWidth: 28, itemStyle: item.type === 'bar' ? { borderRadius: item.stack ? 1 : [4, 4, 0, 0], borderColor: panel, borderWidth: item.stack ? .5 : 0 } : undefined,
      })),
    }, { notMerge: true })
  }, [table, title, valueFormatter, labels, series, dark, sparse, max])

  return (
    <div className="chart">
      <div className="chart-toolbar">
        <span>{title}</span>
        <Button variant="ghost" size="sm" aria-label={table ? tr('Show chart') : tr('Show accessible data table')} title={table ? tr('Show chart') : tr('Show as table')} onClick={() => setTable(!table)}>{table ? <BarChart3 size={16} /> : <Table2 size={16} />}</Button>
      </div>
      {table
        ? <DataTable caption={title} headers={tableHeaders}>{labels.map((label, index) => <tr key={`${label}-${index}`}><td>{label}</td>{series.map((item) => <td key={item.name} data-label={item.name}>{item.data[index] == null ? '—' : valueFormatter(item.data[index] as number)}</td>)}</tr>)}</DataTable>
        : <div ref={element} style={{ height }} role="img" aria-label={title} />}
    </div>
  )
}
