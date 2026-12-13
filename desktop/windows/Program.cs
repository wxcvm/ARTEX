using System.Threading;
using System.Windows.Forms;

namespace Artex.Desktop;

internal static class Program
{
    [STAThread]
    private static void Main()
    {
        using var mutex = new Mutex(initiallyOwned: true, @"Local\ARTEX.Desktop.SingleInstance", out var createdNew);
        if (!createdNew)
        {
            MessageBox.Show("ARTEX 已在运行，请从任务栏打开现有窗口。", "ARTEX",
                MessageBoxButtons.OK, MessageBoxIcon.Information);
            return;
        }

        ApplicationConfiguration.Initialize();
        Application.Run(new MainForm());
    }
}
