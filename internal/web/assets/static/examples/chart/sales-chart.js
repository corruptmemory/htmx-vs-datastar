// SalesChart draws the sales line chart on a canvas with Chart.js.
(function () {
  const colors = { web: '#2563eb', store: '#16a34a', phone: '#d97706', partner: '#9333ea' };

  // draw shows series on canvas: one line per channel, in units or dollars
  // (measure), leaving out the channels whose lower-case name is false in
  // visible. The first call makes the chart; later calls replace its data.
  // Chart.js marks and wraps the arrays it is given, so draw gives it copies
  // and leaves series as it was, even when it is a reactive proxy.
  function draw(canvas, series, measure, visible) {
    const chart = Chart.getChart(canvas) || new Chart(canvas, {
      type: 'line',
      data: { labels: [], datasets: [] },
      options: {
        maintainAspectRatio: false,
        interaction: { mode: 'index', intersect: false },
        elements: { point: { radius: 0 } },
        plugins: { legend: { display: false } },
      },
    });
    chart.data.labels = [...series.days];
    chart.data.datasets = series.channels.map((c) => {
      const key = c.name.toLowerCase();
      return {
        label: c.name,
        data: [...c[measure]],
        borderColor: colors[key],
        backgroundColor: colors[key],
        borderWidth: 2,
        hidden: visible[key] === false,
      };
    });
    chart.update('none');
  }

  window.SalesChart = { draw };
})();
