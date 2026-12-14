-- Written by the Gold Forever companion and replaced on every refresh: do not edit.
GoldForever_Prices = {
  v = 1,
  at = 1761148800,
  characters = {
    { realm = "Soulseeker", name = "Goldsmith" },
    { realm = "Zul'jin \"EU\"", name = "\195\134rendil" },
  },
  plans = {
    [""] = {
      ["Goldsmith"] = { market = "forever-EU-normal-horde", professions = {
        [171] = { skill=150,computedAt=1796811300,scannedAt=1796806800,
          auction = { to=300,cost=494112,back=588230,crafts=230,training=50000,ranks={{rank="Artisan",at=225,cost=50000,level=35}},recipesToBuy={{recipeId=6624,at=164,itemId=5642,price=1800,vendor=true}},trainers={{npcId=3347,map=1454,x=55.6,y=36.8}},steps={
            {from=150,to=164,recipeId=7837,itemId=6371,crafts=23,buyCrafts=27,reagents={{itemId=3371,count=1},{itemId=6359,count=2}},cost=2341,back=3446,sold="none",learn=true,trainingCost=900},
            {from=164,to=185,recipeId=6624,itemId=5634,crafts=23,buyCrafts=24,reagents={{itemId=3372,count=1},{itemId=3820,count=1},{itemId=6370,count=2}},cost=10675,back=10546,sold="week",perWeek=2744,buy={itemId=5642,price=1800,vendor=true}},
          } },
          vendor = { to=300,cost=320363,back=102000,crafts=210,training=50000,steps={
            {from=150,to=300,recipeId=7837,itemId=6371,crafts=210,buyCrafts=240,reagents={{itemId=3371,count=1},{itemId=6359,count=2}},cost=320363,back=102000,sold="none",learn=true,trainingCost=900},
          } },
        },
      } },
    },
    ["Zul'jin \"EU\""] = {
      ["\195\134rendil"] = { market = "forever-EU-normal-alliance", professions = {
        [333] = { skill=150,computedAt=1796811300,
          auction = { to=300,cost=494112,back=588230,crafts=230,training=50000,ranks={{rank="Artisan",at=225,cost=50000,level=35}},recipesToBuy={{recipeId=6624,at=164,itemId=5642,price=1800,vendor=true}},trainers={{npcId=3347,map=1454,x=55.6,y=36.8}},steps={
            {from=150,to=164,recipeId=7837,itemId=6371,crafts=23,buyCrafts=27,reagents={{itemId=3371,count=1},{itemId=6359,count=2}},cost=2341,back=3446,sold="none",learn=true,trainingCost=900,madeWith={{itemId=2840,count=356,recipeId=2657,skillLine=186,learn=true},{itemId=2841,count=12,recipeId=2659,skillLine=186,on="Alt"}}},
            {from=164,to=185,recipeId=6624,itemId=5634,crafts=23,buyCrafts=24,reagents={{itemId=3372,count=1},{itemId=3820,count=1},{itemId=6370,count=2}},cost=10675,back=10546,sold="week",perWeek=2744,buy={itemId=5642,price=1800,vendor=true},madeWith={{itemId=3576,count=24,recipeId=3304,skillLine=186}}},
          } },
          vendor = { to=280,cost=320363,back=102000,crafts=210,training=50000,unpricedSteps=2,gaps={{from=280,to=300}},steps={
            {from=150,to=300,recipeId=7837,crafts=210,buyCrafts=240,reagents={{itemId=3371,count=1},{itemId=6359,count=2}},back=102000,sold="none",learn=true,trainingCost=900,tool=true,buyTools={{itemId=6219,price=144,vendor=true}}},
          } },
        },
      } },
    },
  },
  markets = {
    ["forever-BETA-normal-horde"] = {
      [2589] = { 1234, 1100, 1, 1761140000 },
      [2592] = { 9007199254740991, 5, 12, 1761148799 },
      [14047] = { 0, 0, 3, 1761100000 },
    },
  },
}
