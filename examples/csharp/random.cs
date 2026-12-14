// Prints a random number every second and answers lines sent to stdin.
// Run with: dotnet run (in a console project containing this file)
using System;
using System.Threading;
using System.Threading.Tasks;

class Program
{
    static void Main()
    {
        Task.Run(() =>
        {
            string? line;
            while ((line = Console.ReadLine()) != null)
                Console.WriteLine($"received: {line}");
        });
        var rng = new Random();
        while (true)
        {
            Console.WriteLine(rng.Next(100));
            Thread.Sleep(1000);
        }
    }
}
